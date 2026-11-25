# Dépannage

Problèmes courants et leurs solutions.

## Authentification

### "invalid OSP" au login

Réponse `401`, `invalid_credentials`. L'OSP envoyé ne correspond à aucun compte : faute de frappe, ou OSP remplacé depuis (`/auth/rotate` invalide l'ancien). Solution :

1. Si vous avez un token de session valide, utilisez `/auth/rotate` pour générer un nouvel OSP
2. Sinon, créez un nouveau compte avec `/auth/register` (l'ancien compte reste inaccessible)

### "invalid token" (token expiré)

L'API répond `401` `invalid token` pour un access token JWT invalide ou expiré (durée de vie : 15 minutes). Utilisez le refresh token :

```bash
curl -X POST https://ostrakon.example.com/api/v1/auth/refresh \
  -H "Content-Type: application/json" \
  -d '{"refresh_token": "your-refresh-token"}'
```

## Rate Limiting

### HTTP 429 "Too Many Requests"

Vous avez dépassé la limite de requêtes. La réponse porte `error: "rate_limit_exceeded"`, et les headers `X-RateLimit-Limit`, `X-RateLimit-Remaining`, `X-RateLimit-Reset` (timestamp Unix de la prochaine remise à zéro, la limite se compte par minute) et `X-RateLimit-Type`. Il n'y a pas de header `Retry-After` : attendez `X-RateLimit-Reset`.

Les limites des requêtes authentifiées (JWT ou clé API) sont **par compte** et dépendent du plan, en requêtes par minute :

| Type | Free | Premium | Enterprise |
|------|------|---------|------------|
| Lecture (`GET`) | 120 | 6 000 | 30 000 |
| Écriture (`POST`, `PATCH`, `DELETE`) | 60 | 3 000 | 15 000 |
| Envoi d'événements (`/events`, `/events/batch`) | 300 | 10 000 | 50 000 |
| Statistiques et lecture d'événements | 600 | 12 000 | 60 000 |

Les endpoints publics (`/public/*`) sont limités **par IP** : 30 req/min en général, 120 req/min pour les statistiques. L'inscription est limitée à 5 par heure et par IP. Un trigger public a en plus un quota d'événements par heure et par jour (`quota_exceeded`, `429`).

**Solutions :**
- Implémentez un backoff exponentiel
- Batchez les événements avec `/events/batch`
- Un JWT et une clé API du même compte partagent les mêmes compteurs : plusieurs clés n'augmentent pas la limite

## SSE (Server-Sent Events)

### Connexion qui se ferme immédiatement

1. Vérifiez que le token est valide (pas expiré) et qu'il part dans un header (`Authorization` ou `X-API-Key`), pas dans l'URL
2. Vérifiez que vous avez le scope `trigger:stats` sur le trigger (`trigger:stats:<id>`, ou `trigger:stats:*` pour `/events/stream`) : `trigger:read` ne suffit pas
3. Pour les triggers publics, utilisez l'endpoint `/public/events/stream/{id}`
4. Un `503` `too_many_connections` signifie que la limite de streams ouverts est atteinte : fermez ceux que vous n'utilisez plus

### Pas de données reçues

1. Vérifiez que des événements sont bien émis sur le trigger
2. La connexion SSE peut prendre quelques secondes pour s'établir
3. Vérifiez que votre client supporte `text/event-stream`
4. Les messages sont nommés (`connected`, `event`, `heartbeat`) : avec `EventSource`, `onmessage` ne reçoit rien, utilisez `addEventListener` (voir [Real-time Events](/docs/guides/events))

## API Keys

### "invalid API key"

1. La clé a peut-être été révoquée — vérifiez dans **Paramètres > Développeur > Clés API**
2. Vérifiez le header : `X-API-Key: sk_...`
3. Les scopes de la clé couvrent-ils l'opération demandée ? Un `403` nomme le scope manquant (`required scope: ...`)

## Erreurs de requête

### HTTP 400 `unknown_field`

L'API rejette un corps JSON qui contient un champ que l'endpoint ne connaît pas, et le nomme :

```json
{"error": "unknown_field", "message": "unknown field \"descripton\""}
```

C'est le plus souvent une faute de frappe (`descripton` pour `description`) ou un champ copié depuis un autre endpoint. Supprimez-le ou renommez-le : la référence de l'API liste les champs de chaque endpoint. Seule la structure du corps est stricte ; l'objet `metadata` d'un événement reste libre et accepte n'importe quelle clé.

## Performances

### Événements lents à apparaître

Les événements sont bufferisés avant écriture en base. Délai typique : environ 1 seconde.
Pour du temps réel, utilisez SSE.

### Dashboard lent

- Réduisez la plage de temps du sélecteur
- Filtrez par groupe pour limiter les données affichées
