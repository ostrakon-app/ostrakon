# Triggers & Events

Les triggers sont le cœur de BeCounted. Ils permettent d'organiser et de tracker vos événements.

## Qu'est-ce qu'un Trigger ?

Un **trigger** est un conteneur logique qui regroupe des événements similaires. Pensez-y comme une catégorie ou un compteur nommé.

Exemples de triggers :
- "Page Views" - Vues de pages sur votre site
- "User Signups" - Inscriptions utilisateur
- "API Requests" - Appels à votre API
- "Button Clicks" - Clics sur un bouton spécifique

## Créer un Trigger

```bash
curl -X POST https://api.becounted.io/api/v1/triggers \
  -H "X-API-Key: sk_votre_cle" \
  -H "Content-Type: application/json" \
  -d '{
    "name": "Page Views",
    "description": "Track des vues de pages",
    "tags": ["analytics", "frontend"],
    "color": "#3B82F6",
    "icon": "visibility"
  }'
```

### Propriétés

| Propriété | Type | Description |
|-----------|------|-------------|
| `name` | string | Nom du trigger (requis) |
| `description` | string | Description optionnelle |
| `tags` | string[] | Tags pour organiser |
| `color` | string | Couleur hex pour l'UI |
| `icon` | string | Icône Material Symbols |
| `eventMode` | string | "increment" ou "custom" |

## Envoyer des événements

### Événement simple

```bash
curl -X POST https://api.becounted.io/api/v1/triggers/{id}/events \
  -H "X-API-Key: sk_votre_cle" \
  -H "Content-Type: application/json" \
  -d '{}'
```

### Événement avec métadonnées

```bash
curl -X POST https://api.becounted.io/api/v1/triggers/{id}/events \
  -H "X-API-Key: sk_votre_cle" \
  -H "Content-Type: application/json" \
  -d '{
    "metadata": {
      "page": "/products",
      "userId": "user_123",
      "referrer": "google.com",
      "device": "mobile"
    }
  }'
```

### Événements en batch

Pour de meilleures performances, envoyez plusieurs événements à la fois :

```bash
curl -X POST https://api.becounted.io/api/v1/triggers/{id}/events/batch \
  -H "X-API-Key: sk_votre_cle" \
  -H "Content-Type: application/json" \
  -d '{
    "events": [
      {"metadata": {"page": "/home"}},
      {"metadata": {"page": "/about"}},
      {"metadata": {"page": "/contact"}}
    ]
  }'
```

Une réponse `202` signifie que l'événement est accepté en mémoire, pas encore écrit en base. Il est enregistré quelques instants plus tard (environ 1 s par défaut). Si le serveur s'arrête brutalement, l'événement peut être perdu (un tampon plein, ou un arrêt du serveur en cours, renvoient `503`) : voir la page "Ingest durability" de la documentation du dépôt (`docs/features/ingest-durability.md`).

## Récupérer les statistiques

```bash
curl https://api.becounted.io/api/v1/triggers/{id}/stats \
  -H "X-API-Key: sk_votre_cle"
```

Réponse :

```json
{
  "triggerId": "trg_abc123",
  "total": 15420,
  "today": 342,
  "thisWeek": 2156,
  "thisMonth": 8934,
  "buckets": [
    {"timestamp": "2024-01-15T00:00:00Z", "count": 156},
    {"timestamp": "2024-01-15T01:00:00Z", "count": 203},
    ...
  ]
}
```

## Triggers publics

Rendez un trigger accessible publiquement (sans authentification) :

```bash
curl -X PATCH https://api.becounted.io/api/v1/triggers/{id} \
  -H "X-API-Key: sk_votre_cle" \
  -H "Content-Type: application/json" \
  -d '{
    "isPublic": true,
    "slug": "mon-compteur-public"
  }'
```

### Accéder à un trigger public

```bash
# Par ID
curl https://api.becounted.io/api/v1/public/triggers/{id}

# Par slug
curl -X POST https://api.becounted.io/api/v1/public/trigger/mon-compteur-public
```

## Partager l'accès

Partagez l'accès à un trigger avec d'autres utilisateurs :

```bash
curl -X POST https://api.becounted.io/api/v1/triggers/{id}/access \
  -H "Authorization: Bearer TOKEN" \
  -H "Content-Type: application/json" \
  -d '{
    "email": "collegue@example.com",
    "permissions": ["read", "write"]
  }'
```

## Transférer un trigger

Transférez la propriété d'un trigger à un autre utilisateur :

```bash
curl -X POST https://api.becounted.io/api/v1/triggers/{id}/transfer \
  -H "Authorization: Bearer TOKEN" \
  -H "Content-Type: application/json" \
  -d '{
    "newOwnerId": "account_xyz"
  }'
```

## Supprimer un trigger

```bash
curl -X DELETE https://api.becounted.io/api/v1/triggers/{id} \
  -H "X-API-Key: sk_votre_cle"
```

> **Attention** : La suppression d'un trigger efface également tous ses événements.

## Bonnes pratiques

1. **Nommage cohérent** - Utilisez une convention : `category_action` (ex: `user_signup`, `page_view`)

2. **Tags pertinents** - Facilitez la recherche avec des tags utiles

3. **Métadonnées structurées** - Gardez une structure cohérente pour vos métadonnées

4. **Batch quand possible** - Groupez les événements pour réduire les appels API
