# API Keys

Les clés API permettent un accès programmatique à BeCounted sans avoir à gérer des sessions utilisateur.

## Quand utiliser une API Key

- Applications serveur (Node.js, Python, Go, etc.)
- Scripts d'automatisation
- Intégrations CI/CD
- IoT et systèmes embarqués

## Créer une clé API

### Via l'interface web

1. Connectez-vous à votre compte
2. Allez dans **Profile** > **API Keys**
3. Cliquez sur **Create New Key**
4. Donnez un nom descriptif et sélectionnez les scopes

### Via l'API

```bash
curl -X POST https://api.becounted.io/api/v1/keys \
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
  "id": "key_abc123",
  "name": "production-server",
  "key": "sk_live_xxxxxxxxxxxxxxxxxxxx",
  "scopes": ["trigger:read:*", "trigger:hit:*"],
  "createdAt": "2024-01-15T10:30:00Z"
}
```

> **Important** : La clé complète (`sk_...`) n'est affichée qu'une seule fois. Sauvegardez-la !

## Utiliser une API Key

Ajoutez la clé dans le header `X-API-Key` :

```bash
curl https://api.becounted.io/api/v1/triggers \
  -H "X-API-Key: sk_live_xxxxxxxxxxxxxxxxxxxx"
```

## Scopes disponibles

| Scope | Description |
|-------|-------------|
| `trigger:hit:*` | Envoyer des événements à tous les triggers (`trigger:hit:<id>` pour un seul) |
| `trigger:read:*` | Lire les triggers |
| `trigger:stats:*` | Lire les événements et statistiques |
| `trigger:write:*` | Modifier les paramètres des triggers (n'autorise pas l'envoi d'événements) |
| `trigger:delete:*` | Supprimer des triggers |
| `trigger:manage:*` | Gérer les triggers (inclut tous les droits ci-dessus) |
| `key:manage:*` | Créer et révoquer des clés API |
| `tenant:read:*` | Lire les organisations |

Pour envoyer des événements, il faut `trigger:hit` sur le trigger visé : `trigger:write` ne suffit pas (erreur `403`).

## Bonnes pratiques

### 1. Utilisez des clés séparées par environnement

```bash
# Développement
curl -X POST /api/v1/keys -d '{"name": "dev-server", ...}'

# Production
curl -X POST /api/v1/keys -d '{"name": "prod-server", ...}'
```

### 2. Appliquez le principe du moindre privilège

Ne donnez que les scopes nécessaires :

```json
{
  "name": "event-collector",
  "scopes": ["trigger:hit:*"]  // Pas besoin de read
}
```

### 3. Stockez les clés de façon sécurisée

```bash
# Variables d'environnement
export BECOUNTED_API_KEY="sk_live_xxx"

# Dans votre code
const apiKey = process.env.BECOUNTED_API_KEY;
```

### 4. Faites une rotation régulière

Renouvelez vos clés périodiquement :

1. Créez une nouvelle clé
2. Mettez à jour vos applications
3. Supprimez l'ancienne clé

## Lister vos clés

```bash
curl https://api.becounted.io/api/v1/keys \
  -H "Authorization: Bearer VOTRE_ACCESS_TOKEN"
```

## Révoquer une clé

```bash
curl -X DELETE https://api.becounted.io/api/v1/keys/{keyId} \
  -H "Authorization: Bearer VOTRE_ACCESS_TOKEN"
```

## Exemples d'intégration

### Node.js

```javascript
const BECOUNTED_API_KEY = process.env.BECOUNTED_API_KEY;

async function trackEvent(triggerId, metadata) {
  const response = await fetch(
    `https://api.becounted.io/api/v1/triggers/${triggerId}/events`,
    {
      method: 'POST',
      headers: {
        'X-API-Key': BECOUNTED_API_KEY,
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

API_KEY = os.environ['BECOUNTED_API_KEY']

def track_event(trigger_id, metadata):
    response = requests.post(
        f'https://api.becounted.io/api/v1/triggers/{trigger_id}/events',
        headers={'X-API-Key': API_KEY},
        json={'metadata': metadata}
    )
    return response.json()
```
