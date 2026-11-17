# Authentication

BeCounted utilise un système d'authentification unique appelé **OSP (One Single Password)**.

## Comment fonctionne OSP

Contrairement aux mots de passe traditionnels, l'OSP est régénéré après chaque connexion réussie.

### Flux d'authentification

1. L'utilisateur s'inscrit (sans email) — le système retourne un OSP initial directement
2. L'utilisateur sauvegarde cet OSP et se connecte avec
3. Le système génère de nouveaux tokens JWT et un refresh token (cookie HttpOnly)
4. Pour obtenir un nouvel OSP, utiliser `/auth/rotate`

```
┌─────────┐              ┌─────────┐
│  User   │              │   API   │
└────┬────┘              └────┬────┘
     │                        │
     │ POST /register         │
     │───────────────────────>│
     │                        │
     │ {osp, accountId}       │
     │<───────────────────────│
     │                        │
     │ POST /login {osp}      │
     │───────────────────────>│
     │                        │
     │ {access_token, ...}    │
     │<───────────────────────│
     │                        │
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
    "refresh_token": "eyJhbGciOiJIUzI1NiIs..."
  }'
```

Réponse :

```json
{
  "access_token": "nouveau-access-token",
  "refresh_token": "nouveau-refresh-token",
  "expires_in": 900
}
```

Le refresh token est à usage unique : chaque refresh le remplace par un nouveau, et le rejeu d'un ancien token révoque toute la session (détection de réutilisation).

**Fenêtre de grâce** : deux refresh concurrents (deux onglets, un retry) portent le même token. Si l'ancien token est rejoué dans les 10 secondes (`auth.refresh_reuse_grace`) suivant sa rotation, que son successeur direct est encore valide et que la session n'est pas révoquée, l'API renvoie uniquement un nouvel `access_token` : pas de `refresh_token` ni de cookie, le client garde le successeur reçu par la première réponse. Hors fenêtre, ou si le successeur a déjà été utilisé, c'est une réutilisation et la session est révoquée. `0` désactive la grâce.

## Rotation de l'OSP

Si vous avez perdu votre OSP, vous pouvez le régénérer (connecté) :

```bash
curl -X POST https://api.becounted.io/api/v1/auth/rotate \
  -H "Authorization: Bearer VOTRE_ACCESS_TOKEN"
```

> **Attention** : Cela révoque tous vos refresh tokens et l'ancien OSP ne permet plus de se connecter. Les access tokens déjà émis restent valides jusqu'à leur expiration (15 minutes max).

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
