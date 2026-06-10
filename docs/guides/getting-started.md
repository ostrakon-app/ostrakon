# Getting Started

BeCounted est un service de tracking d'événements avec authentification OSP (One Single Password). Ce guide vous aidera à démarrer rapidement.

## Prérequis

- Un compte BeCounted
- Une clé API ou vos credentials OSP

## Quick Start

### 1. Créer un compte

Inscrivez-vous pour obtenir vos credentials OSP :

```bash
curl -X POST https://api.becounted.io/api/v1/auth/register \
  -H "Content-Type: application/json" \
  -d '{"email": "vous@example.com"}'
```

Vous recevrez votre premier OSP par email.

### 2. Se connecter

Utilisez votre OSP pour obtenir un token d'accès :

```bash
curl -X POST https://api.becounted.io/api/v1/auth/login \
  -H "Content-Type: application/json" \
  -d '{
    "email": "vous@example.com",
    "osp": "votre-osp-recu-par-email"
  }'
```

Réponse :

```json
{
  "accessToken": "eyJ...",
  "refreshToken": "eyJ...",
  "expiresIn": 900,
  "newOsp": "nouveau-osp-pour-prochaine-connexion"
}
```

> **Important** : Sauvegardez le `newOsp` ! C'est votre mot de passe pour la prochaine connexion.

### 3. Créer une clé API

Pour l'accès programmatique, créez une clé API :

```bash
curl -X POST https://api.becounted.io/api/v1/keys \
  -H "Authorization: Bearer VOTRE_ACCESS_TOKEN" \
  -H "Content-Type: application/json" \
  -d '{
    "name": "ma-premiere-cle",
    "scopes": ["triggers:read", "triggers:write", "events:write"]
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
