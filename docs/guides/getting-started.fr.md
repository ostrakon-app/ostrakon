# Démarrage

Ostrakon est un service de tracking d'événements avec authentification OSP (One-Shot Password). Ce guide vous aidera à démarrer rapidement.

## Prérequis

- Un compte Ostrakon
- Une clé API ou vos credentials OSP

## Quick Start

### 1. Créer un compte

L'inscription ne nécessite aucun paramètre. Vous obtenez directement votre premier OSP :

```bash
curl -X POST https://ostrakon.example.com/api/v1/auth/register
```

Réponse :

```json
{
  "osp": "a1b2c3d4e5f6...",
  "account_id": "550e8400-e29b-41d4-a716-446655440000"
}
```

> **Important** : Sauvegardez l'`osp` ! C'est votre unique moyen de vous connecter. Il n'est affiché qu'une fois.

### 2. Se connecter

Utilisez votre OSP pour obtenir un token d'accès :

```bash
curl -X POST https://ostrakon.example.com/api/v1/auth/login \
  -H "Content-Type: application/json" \
  -d '{"osp": "your-osp"}'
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
curl -X POST https://ostrakon.example.com/api/v1/keys \
  -H "Authorization: Bearer VOTRE_ACCESS_TOKEN" \
  -H "Content-Type: application/json" \
  -d '{
    "name": "my-first-key",
    "scopes": ["trigger:manage:*"]
  }'
```

La réponse contient la clé complète (`key`, de la forme `sk_...`), affichée une seule fois : copiez-la.

Créer un trigger demande `trigger:manage` (`trigger:read` et `trigger:hit` ne suffisent pas : `403`). `trigger:manage` couvre aussi l'envoi d'événements et la lecture des statistiques utilisés plus bas. Pour un usage en production, créez plutôt une clé aux scopes réduits (voir [API Keys](/docs/guides/api-keys)).

### 4. Créer un Trigger

Les triggers sont des conteneurs pour vos événements :

```bash
curl -X POST https://ostrakon.example.com/api/v1/triggers \
  -H "X-API-Key: sk_votre_cle_api" \
  -H "Content-Type: application/json" \
  -d '{
    "name": "Page Views",
    "description": "Track page views",
    "tags": ["analytics", "frontend"],
    "color": "#3B82F6"
  }'
```

La réponse contient l'`id` du trigger (un UUID) : c'est le `{triggerId}` des étapes suivantes.

### 5. Envoyer un événement

Trackez vos premiers événements :

```bash
curl -X POST https://ostrakon.example.com/api/v1/triggers/{triggerId}/events \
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

Réponse `202` : l'événement est accepté, il sera écrit en base dans la seconde qui suit.

```json
{ "success": true, "message": "event accepted" }
```

### 6. Voir les statistiques

Récupérez les stats de votre trigger (la dernière heure par défaut, `from`, `to` et `interval` ajustent la fenêtre) :

```bash
curl https://ostrakon.example.com/api/v1/triggers/{triggerId}/stats \
  -H "X-API-Key: sk_votre_cle_api"
```

Réponse :

```json
{
  "trigger_id": "550e8400-e29b-41d4-a716-446655440000",
  "from": "2024-01-15T09:30:00Z",
  "to": "2024-01-15T10:30:00Z",
  "total": 5,
  "buckets": [{ "time": "2024-01-15T10:00:00Z", "count": 5 }]
}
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

Voir [Organisations (Tenants)](/docs/guides/tenants).

### Panes

Un **pane** est un graphique enregistré sur l'Aperçu d'un trigger ou d'un groupe. Voir [Panes](/docs/guides/panes).

## Prochaines étapes

- [Authentication](/docs/guides/authentication) - Comprendre le système OSP
- [API Keys](/docs/guides/api-keys) - Gérer vos clés API
- [Triggers & Events](/docs/guides/triggers) - Approfondir les triggers
- [Organisations (Tenants)](/docs/guides/tenants) - Équipes, rôles et invitations
- [Panes](/docs/guides/panes) - Graphiques enregistrés sur les triggers et groupes
- [Real-time Events](/docs/guides/events) - Streaming avec SSE
