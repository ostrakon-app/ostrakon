# Getting Started

BeCounted est un service de tracking d'événements avec authentification OSP (One Single Password). Ce guide vous aidera à démarrer rapidement.

## Prérequis

- Un compte BeCounted
- Une clé API ou vos credentials OSP

## Quick Start

### 1. Créer un compte

L'inscription ne nécessite aucun paramètre. Vous obtenez directement votre premier OSP :

```bash
curl -X POST https://api.becounted.io/api/v1/auth/register
```

Réponse :

```json
{
  "osp": "a1b2c3d4e5f6...",
  "accountId": "550e8400-e29b-41d4-a716-446655440000"
}
```

> **Important** : Sauvegardez l'`osp` ! C'est votre unique moyen de vous connecter.

### 2. Se connecter

Utilisez votre OSP pour obtenir un token d'accès :

```bash
curl -X POST https://api.becounted.io/api/v1/auth/login \
  -H "Content-Type: application/json" \
  -d '{"osp": "votre-osp"}'
```

Réponse :

```json
{
  "access_token": "eyJ...",
  "refresh_token": "eyJ...",
  "expires_in": 900
}
```

Le refresh token est aussi stocké dans un cookie HttpOnly pour plus de sécurité.

### 3. Créer une clé API

Pour l'accès programmatique, créez une clé API :

```bash
curl -X POST https://api.becounted.io/api/v1/keys \
  -H "Authorization: Bearer VOTRE_ACCESS_TOKEN" \
  -H "Content-Type: application/json" \
  -d '{
    "name": "ma-premiere-cle",
    "scopes": ["trigger:read:*", "trigger:write:*", "events:write:*"]
  }'
```

### 4. Créer un Trigger

Les triggers sont des conteneurs pour vos événements :

```bash
curl -X POST https://api.becounted.io/api/v1/triggers \
  -H "X-API-Key: sk_votre_cle_api" \
  -H "Content-Type: application/json" \
  -d '{
    "name": "Page Views",
    "description": "Track des vues de pages",
    "tags": ["analytics", "frontend"],
    "color": "#3B82F6"
  }'
```

### 5. Envoyer un événement

Trackez vos premiers événements :

```bash
curl -X POST https://api.becounted.io/api/v1/triggers/{triggerId}/events \
  -H "X-API-Key: sk_votre_cle_api" \
  -H "Content-Type: application/json" \
  -d '{
    "metadata": {
      "page": "/home",
      "userId": "user_123",
      "browser": "Chrome"
    }
  }'
```

### 6. Voir les statistiques

Récupérez les stats de votre trigger :

```bash
curl https://api.becounted.io/api/v1/triggers/{triggerId}/stats \
  -H "X-API-Key: sk_votre_cle_api"
```

## Concepts clés

### Triggers

Un **trigger** est un conteneur logique pour regrouper des événements similaires. Par exemple :
- "Page Views" pour les vues de pages
- "User Signups" pour les inscriptions
- "API Calls" pour les appels API

### Events

Un **event** est une occurrence unique associée à un trigger. Chaque événement peut contenir des métadonnées personnalisées.

### Tenants

Les **tenants** permettent d'organiser vos triggers en équipes ou organisations avec des membres et des rôles.

## Prochaines étapes

- [Authentication](/docs/guides/authentication) - Comprendre le système OSP
- [API Keys](/docs/guides/api-keys) - Gérer vos clés API
- [Triggers & Events](/docs/guides/triggers) - Approfondir les triggers
- [Real-time Events](/docs/guides/events) - Streaming avec SSE
