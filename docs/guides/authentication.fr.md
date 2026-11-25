# Authentification

Ostrakon utilise un système d'authentification unique appelé **OSP (One-Shot Password)**.

## Comment fonctionne OSP

Contrairement aux mots de passe traditionnels, vous ne choisissez pas votre OSP : le serveur le génère à l'inscription. Il reste valable pour chaque connexion jusqu'à ce que vous le régénériez avec `/auth/rotate`.

### Flux d'authentification

1. L'utilisateur s'inscrit (sans email) — le système retourne un OSP initial directement
2. L'utilisateur sauvegarde cet OSP et se connecte avec (autant de fois que nécessaire)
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
     │ {osp, account_id}      │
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
curl https://ostrakon.example.com/api/v1/triggers \
  -H "Authorization: Bearer eyJhbGciOiJIUzI1NiIs..."
```

### Rafraîchir le token

Quand l'access token expire, utilisez le refresh token :

```bash
curl -X POST https://ostrakon.example.com/api/v1/auth/refresh \
  -H "Content-Type: application/json" \
  -d '{
    "refresh_token": "eyJhbGciOiJIUzI1NiIs..."
  }'
```

Réponse :

```json
{
  "access_token": "new-access-token",
  "refresh_token": "new-refresh-token",
  "expires_in": 900
}
```

Le refresh token est à usage unique : chaque refresh le remplace par un nouveau, et le rejeu d'un ancien token révoque toute la session (détection de réutilisation).

**Fenêtre de grâce** : deux refresh concurrents (deux onglets, un retry) portent le même token. Si l'ancien token est rejoué dans les 10 secondes (`auth.refresh_reuse_grace`) suivant sa rotation, que son successeur direct est encore valide et que la session n'est pas révoquée, l'API renvoie uniquement un nouvel `access_token` : pas de `refresh_token` ni de cookie, le client garde le successeur reçu par la première réponse. Hors fenêtre, ou si le successeur a déjà été utilisé, c'est une réutilisation et la session est révoquée. `0` désactive la grâce.

## Rotation de l'OSP

Si vous avez perdu votre OSP, vous pouvez le régénérer (connecté) :

```bash
curl -X POST https://ostrakon.example.com/api/v1/auth/rotate \
  -H "Authorization: Bearer VOTRE_ACCESS_TOKEN"
```

Réponse :

```json
{
  "message": "OSP rotated successfully. Refresh tokens revoked, old OSP no longer valid. ...",
  "osp": "new-osp"
}
```

La rotation exige un JWT : une clé API ne peut pas la faire.

> **Attention** : Cela révoque tous vos refresh tokens et l'ancien OSP ne permet plus de se connecter. Les access tokens déjà émis restent valides jusqu'à leur expiration (15 minutes max).

## Déconnexion

### Déconnexion simple

Invalide uniquement le refresh token fourni (le serveur lit d'abord le cookie `bc_refresh`, puis le champ `refresh_token` du corps) :

```bash
curl -X POST https://ostrakon.example.com/api/v1/auth/logout \
  -H "Authorization: Bearer VOTRE_ACCESS_TOKEN" \
  -H "Content-Type: application/json" \
  -d '{
    "refresh_token": "your-refresh-token"
  }'
```

### Déconnexion de toutes les sessions

Invalide tous les refresh tokens de votre compte. Cette route exige un JWT : une clé API reçoit un `403` :

```bash
curl -X POST https://ostrakon.example.com/api/v1/auth/logout-all \
  -H "Authorization: Bearer VOTRE_ACCESS_TOKEN"
```

## Sessions, historique et suppression du compte

Ces routes exigent un JWT (pas de clé API) :

- `GET /auth/sessions` liste les sessions actives (`id`, `device`, `ip`, `created_at`, `last_seen_at`, `expires_at`, `current`), `DELETE /auth/sessions/{id}` en révoque une.
- `GET /auth/login-history` donne l'historique des connexions, déconnexions et rotations (`event_type`, `success`, `ip`, `device`, `created_at`).
- `DELETE /auth/account` supprime le compte et toutes ses données, de façon irréversible. Le corps doit contenir votre OSP : `{"osp": "your-osp"}`. Réponse `202` : l'accès est coupé tout de suite, l'effacement se termine en arrière-plan.

## Bonnes pratiques de sécurité

1. **Ne partagez jamais votre OSP** - C'est votre mot de passe unique
2. **Stockez les tokens de façon sécurisée** - Utilisez des cookies httpOnly ou un stockage sécurisé
3. **Utilisez des API Keys pour les serveurs** - Pas de tokens utilisateur côté serveur
4. **Implémentez le refresh automatique** - Rafraîchissez avant expiration
5. **Déconnectez-vous proprement** - Invalidez les tokens non utilisés
