# Triggers et événements

Les triggers sont le cœur de Ostrakon. Ils permettent d'organiser et de tracker vos événements.

## Qu'est-ce qu'un Trigger ?

Un **trigger** est un conteneur logique qui regroupe des événements similaires. Pensez-y comme une catégorie ou un compteur nommé.

Exemples de triggers :
- "Page Views" - Vues de pages sur votre site
- "User Signups" - Inscriptions utilisateur
- "API Requests" - Appels à votre API
- "Button Clicks" - Clics sur un bouton spécifique

## Créer un Trigger

```bash
curl -X POST https://ostrakon.example.com/api/v1/triggers \
  -H "X-API-Key: sk_votre_cle" \
  -H "Content-Type: application/json" \
  -d '{
    "name": "Page Views",
    "description": "Track page views",
    "tags": ["analytics", "frontend"],
    "color": "#3B82F6"
  }'
```

Créer un trigger demande le scope `trigger:manage` (un JWT l'a d'office). La réponse contient l'`id` du trigger. Le nom doit être unique dans votre compte (`409` `name_exists` sinon).

### Propriétés

| Propriété | Type | Description |
|-----------|------|-------------|
| `name` | string | Nom du trigger (requis) |
| `slug` | string | Identifiant lisible pour les accès publics par slug |
| `description` | string | Description optionnelle |
| `tags` | string[] | Tags pour organiser |
| `color` | string | Couleur hex pour l'UI |
| `visibility` | string | `private` (défaut) ou `public` |
| `allow_public_events` | boolean | Autorise les visiteurs anonymes à envoyer des événements (trigger public) |
| `event_mode` | string | `click` (événements unitaires seulement), `batch` ou `both` (défaut) : ces deux derniers acceptent aussi `/events/batch` |
| `max_batch_size` | integer | Taille maximale d'un batch pour ce trigger (1 à 100) |
| `group_id` | string | UUID du [groupe](/docs/guides/groups) du trigger |

Les noms de champs sont en snake_case. Un champ inconnu est ignoré sans erreur : une faute de frappe ne change rien.

## Envoyer des événements

### Événement simple

```bash
curl -X POST https://ostrakon.example.com/api/v1/triggers/{id}/events \
  -H "X-API-Key: sk_votre_cle" \
  -H "Content-Type: application/json" \
  -d '{}'
```

### Événement avec métadonnées

```bash
curl -X POST https://ostrakon.example.com/api/v1/triggers/{id}/events \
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

Pour de meilleures performances, envoyez plusieurs événements à la fois (100 au maximum par requête). Un trigger en `event_mode: "click"` refuse le batch (`403`, `batch_not_allowed`) :

```bash
curl -X POST https://ostrakon.example.com/api/v1/triggers/{id}/events/batch \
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
curl https://ostrakon.example.com/api/v1/triggers/{id}/stats \
  -H "X-API-Key: sk_votre_cle"
```

Lire les statistiques demande le scope `trigger:stats` sur le trigger. Par défaut, la fenêtre est la dernière heure ; `from`, `to` (ex. `now-24h`), `interval` (ex. `1h`) et `filter` (JSON sur les métadonnées) la changent :

```bash
curl "https://ostrakon.example.com/api/v1/triggers/{id}/stats?from=now-24h&interval=1h" \
  -H "X-API-Key: sk_votre_cle"
```

Réponse :

```json
{
  "trigger_id": "550e8400-e29b-41d4-a716-446655440000",
  "from": "2024-01-15T09:30:00Z",
  "to": "2024-01-15T10:30:00Z",
  "total": 1523,
  "buckets": [
    {"time": "2024-01-15T09:00:00Z", "count": 156},
    {"time": "2024-01-15T10:00:00Z", "count": 203}
  ]
}
```

Seuls les intervalles qui contiennent des événements figurent dans `buckets`.

## Triggers publics

Rendez un trigger accessible publiquement (sans authentification) :

```bash
curl -X PATCH https://ostrakon.example.com/api/v1/triggers/{id} \
  -H "X-API-Key: sk_votre_cle" \
  -H "Content-Type: application/json" \
  -d '{
    "visibility": "public",
    "slug": "my-public-counter"
  }'
```

### Accéder à un trigger public

`GET` lit le trigger, sans authentification :

```bash
# By ID
curl https://ostrakon.example.com/api/v1/public/triggers/{id}

# By slug
curl https://ostrakon.example.com/api/v1/public/trigger/my-public-counter
```

Les statistiques publiques sont sur `/public/triggers/{id}/stats`. Un `POST` ne lit rien : il enregistre un événement, et seulement si le trigger a `allow_public_events: true` (à activer avec un `PATCH`, sinon `403`) :

```bash
curl -X POST https://ostrakon.example.com/api/v1/public/trigger/my-public-counter \
  -H "Content-Type: application/json" \
  -d '{"metadata": {"source": "widget"}}'
```

## Partager l'accès

Donnez à un autre compte un accès à un trigger, par son `account_id` (JWT ou clé `trigger:manage`) :

```bash
curl -X POST https://ostrakon.example.com/api/v1/triggers/{id}/access \
  -H "Authorization: Bearer TOKEN" \
  -H "Content-Type: application/json" \
  -d '{
    "account_id": "550e8400-e29b-41d4-a716-446655440000",
    "permissions": ["read", "stats"]
  }'
```

| Permission | Donne accès à |
|------------|---------------|
| `read` | Le trigger et ses métadonnées |
| `stats` | Les données : statistiques et événements |
| `hit` | L'envoi d'événements |
| `manage` | Tout, y compris le partage |

`GET /triggers/{id}/access` liste les accès (`id`, `account_id`, `permissions`, `granted_by`, `granted_at`), `DELETE /triggers/{id}/access/{accessId}` en révoque un. Sans connaître l'`account_id` de la personne, créez une invitation (`POST /triggers/{id}/invitations`, avec `permissions` et `expires_in_hours`) : elle l'accepte avec `POST /invitations/{token}/accept`.

## Transférer un trigger

Un trigger passe de votre compte personnel à une organisation (tenant) dont vous êtes owner ou admin, ou d'une organisation à un compte. Un trigger personnel ne se transfère pas directement à un autre compte. Il faut un JWT (une clé API ne peut pas transférer).

```bash
curl -X POST https://ostrakon.example.com/api/v1/triggers/{id}/transfer \
  -H "Authorization: Bearer TOKEN" \
  -H "Content-Type: application/json" \
  -d '{
    "target_type": "tenant",
    "target_id": "550e8400-e29b-41d4-a716-446655440000"
  }'
```

`target_type` vaut `tenant` (`target_id` est l'organisation) ou `account` (`target_id` est le compte qui reçoit le trigger, depuis une organisation). Le trigger devient privé et quitte son groupe. Voir [Organisations (Tenants)](/docs/guides/tenants) pour les rôles et les limites.

## Supprimer un trigger

```bash
curl -X DELETE https://ostrakon.example.com/api/v1/triggers/{id} \
  -H "X-API-Key: sk_votre_cle"
```

Modifier (`PATCH`) et supprimer un trigger demandent `trigger:manage`. La réponse est `204`.

> **Attention** : La suppression d'un trigger efface également tous ses événements.

## Bonnes pratiques

1. **Nommage cohérent** - Utilisez une convention : `category_action` (ex: `user_signup`, `page_view`)

2. **Tags pertinents** - Facilitez la recherche avec des tags utiles

3. **Métadonnées structurées** - Gardez une structure cohérente pour vos métadonnées

4. **Batch quand possible** - Groupez les événements pour réduire les appels API
