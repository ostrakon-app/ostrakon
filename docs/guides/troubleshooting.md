# Troubleshooting

Problèmes courants et leurs solutions.

## Authentification

### "invalid OSP" au login

Votre OSP a déjà été utilisé ou est invalide. Solution :

1. Si vous avez un token de session valide, utilisez `/auth/rotate` pour générer un nouvel OSP
2. Sinon, créez un nouveau compte avec `/auth/register`

### "token expired"

L'access token JWT a expiré (durée de vie : 15 minutes). Utilisez le refresh token :

```bash
curl -X POST https://api.becounted.io/api/v1/auth/refresh \
  -H "Content-Type: application/json" \
  -d '{"refresh_token": "votre-refresh-token"}'
```

## Rate Limiting

### HTTP 429 "Too Many Requests"

Vous avez dépassé la limite de requêtes. Le header `Retry-After` indique le délai d'attente en secondes.

| Type | Limite | Scope |
|------|--------|-------|
| General API | 300 req/min | Par IP (authentifié) |
| Event ingestion | 1000 req/min | Par trigger |
| Stats | 60 req/min | Par IP |
| Public endpoints | 30 req/min | Par IP |

**Solutions :**
- Implémentez un backoff exponentiel
- Batchez les événements avec `/events/batch`
- Utilisez des API Keys (limites plus élevées que les IP publiques)

## SSE (Server-Sent Events)

### Connexion qui se ferme immédiatement

1. Vérifiez que le token est valide (pas expiré)
2. Vérifiez que vous avez les droits sur le trigger (`trigger:read:<id>`)
3. Pour les events publics, utilisez l'endpoint `/public/events/stream/{id}`

### Pas de données reçues

1. Vérifiez que des événements sont bien émis sur le trigger
2. La connexion SSE peut prendre quelques secondes pour s'établir
3. Vérifiez que votre client supporte `text/event-stream`

## API Keys

### "invalid API key"

1. La clé a peut-être été révoquée — vérifiez dans **Settings > API Keys**
2. Vérifiez le header : `X-API-Key: sk_...`
3. Les scopes de la clé couvrent-ils l'opération demandée ?

## Performances

### Événements lents à apparaître

Les événements sont bufferisés avant écriture en base. Délai typique : 1-5 secondes.
Pour du temps réel, utilisez SSE.

### Dashboard lent

- Réduisez la plage de temps du sélecteur
- Filtrez par groupe pour limiter les données affichées

## Données orphelines

### Triggers/groupes d'une organisation supprimée

Avant BEC-178, supprimer une organisation laissait ses triggers et groupes en base
(`owner_type = 'tenant'`, `owner_id` sans organisation correspondante, pas de clé étrangère
sur l'owner polymorphe). La commande d'audit les repère et peut les nettoyer.

Dry-run (par défaut, ne supprime rien) :

```bash
./api audit orphans
```

Sortie : un tableau par type (id, nom, owner_id, nombre d'événements, date de création), puis
les totaux.

Suppression, après relecture du dry-run :

```bash
./api audit orphans --apply
```

- Supprime triggers, groupes, événements et panes liés, dans une seule transaction (tout ou rien).
- Affiche ce qui a été supprimé.
- Ne touche jamais les triggers/groupes personnels (`owner_type = 'account'`).
- Ne jamais lancer `--apply` sur une base de prod ou partagée sans sauvegarde et sans dry-run préalable.
