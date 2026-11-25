# Clés API

Les clés API permettent un accès programmatique à Ostrakon sans avoir à gérer des sessions utilisateur.

## Quand utiliser une API Key

- Applications serveur (Node.js, Python, Go, etc.)
- Scripts d'automatisation
- Intégrations CI/CD
- IoT et systèmes embarqués

## Créer une clé API

### Via l'interface web

1. Connectez-vous à votre compte
2. Allez dans **Paramètres** > **Développeur** > **Clés API**
3. Cliquez sur **Nouvelle clé**
4. Donnez un nom descriptif et sélectionnez les permissions (scopes)

### Via l'API

```bash
curl -X POST https://ostrakon.example.com/api/v1/keys \
  -H "Authorization: Bearer VOTRE_ACCESS_TOKEN" \
  -H "Content-Type: application/json" \
  -d '{
    "name": "production-server",
    "scopes": ["trigger:read:*", "trigger:hit:*"]
  }'
```

Réponse :

```json
{
  "id": "sk_abc123XY",
  "name": "production-server",
  "key": "sk_xxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxx",
  "scopes": ["trigger:read:*", "trigger:hit:*"],
  "created_at": "2024-01-15T10:30:00Z"
}
```

> **Important** : La clé complète (`sk_...`) n'est affichée qu'une seule fois. Sauvegardez-la !

## Utiliser une API Key

Ajoutez la clé dans le header `X-API-Key` :

```bash
curl https://ostrakon.example.com/api/v1/triggers \
  -H "X-API-Key: sk_xxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxx"
```

## Scopes disponibles

| Scope | Description |
|-------|-------------|
| `trigger:hit:*` | Envoyer des événements à tous les triggers (`trigger:hit:<id>` pour un seul) |
| `trigger:read:*` | Lister et lire les triggers |
| `trigger:stats:*` | Lire les événements, statistiques, métadonnées et streams SSE (inclut `read`) |
| `trigger:create:*` | Créer des triggers (et rien d'autre, cible `*` uniquement) |
| `trigger:manage:*` | Créer, modifier, supprimer et partager les triggers (inclut tous les droits `trigger:*`, `hit` compris) |
| `group:read:*` | Lire les groupes et leurs triggers |
| `group:stats:*` | Lire les statistiques des groupes (inclut `read`) |
| `group:manage:*` | Créer, modifier et supprimer les groupes |
| `tenant:read:*` | Lire les organisations |

Pour envoyer des événements, il faut `trigger:hit` (ou `trigger:manage`) sur le trigger visé : `trigger:read` et `trigger:stats` ne suffisent pas (erreur `403`, dont le message nomme le scope manquant). À l'inverse, `trigger:hit` seul ne permet ni de lire ni de créer. `trigger:create` seul permet uniquement `POST /triggers` : ni lister, ni modifier, ni supprimer, ni envoyer d'événements. `trigger:manage` l'inclut.

`trigger:write` et `trigger:delete` existent mais n'ouvrent ni `PATCH` ni `DELETE` : ces routes demandent `trigger:manage`. Le scope `key:manage` n'ouvre rien non plus : créer, lister et révoquer des clés exige un JWT (une clé ne peut pas gérer les clés). Il en va de même pour le transfert de trigger, les sessions et la rotation de l'OSP.

## Clé pour un plugin ou un script qui crée ses triggers

Un plugin ou un script qui crée ses propres triggers puis leur envoie des événements n'a pas besoin de `trigger:manage:*` (qui permet aussi de supprimer, partager et transférer tous les triggers du compte). Donne-lui ces trois scopes :

```json
{
  "name": "my-plugin",
  "scopes": ["trigger:create:*", "trigger:hit:*", "trigger:read:*"]
}
```

- `trigger:create:*` : créer des triggers (`POST /triggers`). Seule la cible `*` est acceptée.
- `trigger:hit:*` : envoyer des événements aux triggers. Il couvre aussi les triggers partagés avec le compte en droit hit.
- `trigger:read:*` : lister et lire les triggers, pour retrouver ceux qui existent déjà.

Cette clé ne peut ni modifier, ni supprimer, ni partager, ni transférer un trigger, ni lire les événements ou les statistiques (`trigger:stats:*`). Créer un trigger compte toujours dans la limite du plan, et un trigger d'organisation demande aussi `tenant:write:<id>`.

## Bonnes pratiques

### 1. Utilisez des clés séparées par environnement

```bash
# Development
curl -X POST https://ostrakon.example.com/api/v1/keys \
  -H "Authorization: Bearer VOTRE_ACCESS_TOKEN" \
  -H "Content-Type: application/json" \
  -d '{"name": "dev-server", "scopes": ["trigger:hit:*"]}'

# Production
curl -X POST https://ostrakon.example.com/api/v1/keys \
  -H "Authorization: Bearer VOTRE_ACCESS_TOKEN" \
  -H "Content-Type: application/json" \
  -d '{"name": "prod-server", "scopes": ["trigger:hit:*"]}'
```

### 2. Appliquez le principe du moindre privilège

Ne donnez que les scopes nécessaires :

```json
{
  "name": "event-collector",
  "scopes": ["trigger:hit:*"]  // No need for read
}
```

### 3. Stockez les clés de façon sécurisée

```bash
# Environment variables
export OSTRAKON_API_KEY="sk_xxx"

# In your code
const apiKey = process.env.OSTRAKON_API_KEY;
```

### 4. Faites une rotation régulière

Renouvelez vos clés périodiquement :

1. Créez une nouvelle clé
2. Mettez à jour vos applications
3. Supprimez l'ancienne clé

## Lister vos clés

```bash
curl https://ostrakon.example.com/api/v1/keys \
  -H "Authorization: Bearer VOTRE_ACCESS_TOKEN"
```

## Révoquer une clé

```bash
curl -X DELETE https://ostrakon.example.com/api/v1/keys/{keyId} \
  -H "Authorization: Bearer VOTRE_ACCESS_TOKEN"
```

`{keyId}` est l'`id` de la clé (`sk_` suivi de 8 caractères, visible dans la liste), pas la clé complète. Réponse `204`.

## Exemples d'intégration

### Node.js

```javascript
const OSTRAKON_API_KEY = process.env.OSTRAKON_API_KEY;

async function trackEvent(triggerId, metadata) {
  const response = await fetch(
    `https://ostrakon.example.com/api/v1/triggers/${triggerId}/events`,
    {
      method: 'POST',
      headers: {
        'X-API-Key': OSTRAKON_API_KEY,
        'Content-Type': 'application/json',
      },
      body: JSON.stringify({ metadata }),
    }
  );
  return response.json();
}
```

### Python

```python
import os
import requests

API_KEY = os.environ['OSTRAKON_API_KEY']

def track_event(trigger_id, metadata):
    response = requests.post(
        f'https://ostrakon.example.com/api/v1/triggers/{trigger_id}/events',
        headers={'X-API-Key': API_KEY},
        json={'metadata': metadata}
    )
    return response.json()
```
