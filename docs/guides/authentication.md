# Authentication

BeCounted utilise un système d'authentification unique appelé **OSP (One Single Password)**.

## Comment fonctionne OSP

Contrairement aux mots de passe traditionnels, l'OSP est régénéré après chaque connexion réussie.

### Flux d'authentification

1. L'utilisateur s'inscrit avec son email
2. Le système génère un OSP initial et l'envoie par email
3. L'utilisateur se connecte avec l'OSP
4. Le système génère un **nouvel OSP** pour la prochaine connexion
5. L'ancien OSP est invalidé

```
┌─────────┐         ┌─────────┐         ┌─────────┐
│  User   │         │   API   │         │  Email  │
└────┬────┘         └────┬────┘         └────┬────┘
     │                   │                   │
     │ POST /register    │                   │
     │──────────────────>│                   │
     │                   │   Send OSP        │
     │                   │──────────────────>│
     │                   │                   │
     │                   │<──────────────────│
     │   "Check email"   │                   │
     │<──────────────────│                   │
     │                   │                   │
     │ POST /login       │                   │
     │──────────────────>│                   │
     │                   │                   │
     │ {tokens, newOsp}  │                   │
     │<──────────────────│                   │
     │                   │                   │
```

## Tokens JWT

Après connexion, vous recevez deux tokens :

| Token | Durée de vie | Usage |
|-------|--------------|-------|
| Access Token | 15 minutes | Authentifier les requêtes API |
| Refresh Token | 7 jours | Obtenir un nouveau access token |

### Utiliser l'Access Token

Ajoutez-le dans le header `Authorization` :

```bash
curl https://api.becounted.io/api/v1/triggers \
  -H "Authorization: Bearer eyJhbGciOiJIUzI1NiIs..."
```

### Rafraîchir le token

Quand l'access token expire, utilisez le refresh token :

```bash
curl -X POST https://api.becounted.io/api/v1/auth/refresh \
  -H "Content-Type: application/json" \
  -d '{
    "refreshToken": "eyJhbGciOiJIUzI1NiIs..."
  }'
```

Réponse :

```json
{
  "accessToken": "nouveau-access-token",
  "refreshToken": "nouveau-refresh-token",
  "expiresIn": 900
}
```

## Rotation de l'OSP

Si vous avez perdu votre OSP, vous pouvez le régénérer (connecté) :

```bash
curl -X POST https://api.becounted.io/api/v1/auth/rotate \
  -H "Authorization: Bearer VOTRE_ACCESS_TOKEN"
```

> **Attention** : Cela invalidera tous vos tokens de session.

## Déconnexion

### Déconnexion simple

Invalide uniquement le refresh token fourni :

```bash
curl -X POST https://api.becounted.io/api/v1/auth/logout \
  -H "Authorization: Bearer VOTRE_ACCESS_TOKEN" \
  -H "Content-Type: application/json" \
  -d '{
    "refreshToken": "votre-refresh-token"
  }'
```

### Déconnexion de toutes les sessions

Invalide tous les refresh tokens de votre compte :

```bash
curl -X POST https://api.becounted.io/api/v1/auth/logout-all \
  -H "Authorization: Bearer VOTRE_ACCESS_TOKEN"
```

## Bonnes pratiques de sécurité

1. **Ne partagez jamais votre OSP** - C'est votre mot de passe unique
2. **Stockez les tokens de façon sécurisée** - Utilisez des cookies httpOnly ou un stockage sécurisé
3. **Utilisez des API Keys pour les serveurs** - Pas de tokens utilisateur côté serveur
4. **Implémentez le refresh automatique** - Rafraîchissez avant expiration
5. **Déconnectez-vous proprement** - Invalidez les tokens non utilisés
