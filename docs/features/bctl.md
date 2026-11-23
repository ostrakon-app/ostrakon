# bctl — BeCounted CLI

**Date:** 2026-04-14
**Status:** Draft (post-review v3)
**Scope:** v1 — user + agent-facing CLI client

## Contexte

BeCounted a une API REST complète et un frontend web, mais aucun client CLI. Les utilisateurs doivent passer par le navigateur pour gérer leurs triggers, et les agents IA n'ont pas d'interface structurée pour interagir avec le système.

`bctl` comble ce manque : un client CLI Go qui parle à l'API, orienté humains au terminal et agents IA/CI.

## Cible

- **Utilisateurs finaux** — gérer triggers, envoyer des events, consulter des stats depuis le terminal
- **Agents IA / CI** — intégrer BeCounted dans des workflows automatisés via JSON structuré et exit codes

## Décisions

| Décision | Choix | Raison |
|----------|-------|--------|
| Langage | Go | Partage des DTOs avec l'API, même `go.mod` |
| Emplacement | `api/cmd/bctl/` | Même module, `go build ./cmd/bctl` à côté de `go build ./cmd/api` |
| Nom du binaire | `bctl` | Court, pas de conflit, suffixe `ctl` reconnu |
| Auth | OSP (JWT) + API key | OSP interactif pour humains, API key pour agents |
| Output | TTY auto-detect + override | Table en terminal, JSON en pipe, `--output` pour forcer |

## Architecture

```
api/cmd/bctl/
  main.go              → entrypoint, version info
  root.go              → cobra root, global flags (--output, --api-key, --quiet)
  auth.go              → login, logout, register, status
  triggers.go          → list, get, create, update, delete
  events.go            → send, list, stats, metadata
  groups.go            → list, get, create, update, delete, triggers, stats
  apikeys.go           → list, create, revoke
  account.go           → me, usage
  config.go            → set, get, list

api/internal/cli/
  client/
    client.go          → HTTP client wrapper (base URL, auth header injection)
    auth.go            → token storage, auto-refresh logic
  output/
    formatter.go       → interface Formatter + table/json/csv implémentations
    detect.go          → TTY detection (isatty)
  config/
    config.go          → Loader (~/.config/bctl/config.yaml), cascade flag→env→file→default
```

### Frontière avec l'API

Le CLI importe :
- `internal/adapter/api/dto/` — structures request/response (source de vérité pour le contrat HTTP)

Le CLI n'importe **pas directement** :
- `internal/core/domain/` — les DTOs ont une dépendance transitive sur domain (les constructeurs `New*Response` prennent des types domain en paramètre). Le CLI ne référence jamais domain directement — il utilise uniquement les structs DTO pour sérialiser les requests et désérialiser les réponses JSON.
- Handlers, middleware, storage, workers, config serveur
- Aucune dépendance sur la base de données ou Redis

Le CLI est un **client HTTP pur** — il sérialise des DTOs request, envoie des requêtes, désérialise les DTOs response. Les constructeurs `New*Response(domain.X)` ne sont jamais appelés côté CLI — seul le JSON unmarshalling dans les structs response est utilisé.

## Auth

### Modèle d'auth BeCounted

BeCounted utilise l'**OSP (One-Shot Password)** — pas de couple email/password. Un OSP est généré à l'inscription et peut être rotaté. Le login se fait avec l'OSP seul.

### Flow OSP → JWT (humain)

```
bctl register
  → POST /auth/register
  → affiche l'OSP + account_id
  → n'affiche QUE l'OSP — ne le stocke pas (l'utilisateur doit le conserver)
  → ⚠️ message: "Save your OSP — it's your only way to log in"

bctl login [--osp <osp>]
  → prompt OSP (stdin) si pas passé en flag
  → POST /auth/login { "osp": "<osp>" }
  → stocke { access_token, refresh_token, expires_at } dans ~/.config/bctl/auth.json
  → permissions 0600

bctl <commande>
  → lit auth.json
  → si access_token expiré : POST /auth/refresh automatique
  → si refresh échoue : exit 2 + message "session expired, run bctl login"
```

### Flow API key (agent)

Résolution par ordre de priorité :
1. Flag `--api-key <key>`
2. Env `BCTL_API_KEY`
3. Fallback sur JWT si aucune API key

L'API key est envoyée dans le header `X-API-Key`. Pas de refresh, pas de stockage local.

### Restrictions d'auth

Certaines opérations requièrent JWT uniquement — les API keys ne peuvent pas :
- Gérer d'autres API keys (prévention d'escalade de privilèges)
- Rotater l'OSP (prévention de lockout)

Le CLI affiche une erreur claire si une commande JWT-only est appelée avec une API key.

### `bctl auth status`

Affiche : account ID, plan, auth method (jwt/api-key), token expiry, limites du plan. En JSON pour les agents.

## Output

### TTY auto-detection

```go
if isTerminal(os.Stdout) && outputFlag == "" {
    format = "table"
} else if outputFlag == "" {
    format = "json"
} else {
    format = outputFlag // --output json|table|csv
}
```

### Structure JSON (agent-friendly)

Le CLI normalise les réponses API dans une enveloppe consistante. L'API retourne des shapes variées (objets, arrays, erreurs avec différents formats) — le CLI les uniformise.

Succès (objet) :
```json
{
  "data": { ... }
}
```

Succès (liste paginée, cursor-based) :
```json
{
  "data": [ ... ],
  "cursor": {
    "next": "2024-01-15T10:29:00Z",
    "has_more": true
  }
}
```

Erreur :
```json
{
  "error": {
    "code": "auth_expired",
    "message": "Session expired, run bctl login"
  }
}
```

### Exit codes

| Code | Signification |
|------|---------------|
| 0 | Succès |
| 1 | Erreur générale (bad request, server error) |
| 2 | Erreur d'authentification (token expiré, clé invalide, OSP requis) |
| 3 | Forbidden (scope insuffisant, JWT-only requis) |
| 4 | Not found (ressource inexistante) |
| 5 | Conflict (ressource déjà existante, limite atteinte) |
| 6 | Rate limited (trop de requêtes) |

### Flag `--quiet`

Supprime tout sauf le résultat brut. Comportement par commande :
- `create` → affiche uniquement l'ID créé
- `api-keys create` → affiche uniquement la clé
- `delete` → rien
- `list` → JSON array brut (sans enveloppe)
- `register` → affiche uniquement l'OSP

## Config

### Fichier

`~/.config/bctl/config.yaml` :

```yaml
endpoint: http://localhost:3000/api/v1
output: table
```

### Cascade de résolution

Pour chaque paramètre : **flag CLI → variable d'env (`BCTL_*`) → config file → valeur par défaut**.

| Paramètre | Flag | Env | Default |
|-----------|------|-----|---------|
| API endpoint | `--endpoint` | `BCTL_ENDPOINT` | `http://localhost:3000/api/v1` |
| Output format | `--output` | `BCTL_OUTPUT` | auto-detect TTY |
| API key | `--api-key` | `BCTL_API_KEY` | — |

### Commandes config

```
bctl config set endpoint https://becounted.example.com/api/v1
bctl config get endpoint
bctl config list
```

## Commandes v1

### auth

| Commande | Description |
|----------|-------------|
| `bctl register` | Crée un compte, affiche l'OSP |
| `bctl login [--osp <osp>]` | Auth via OSP (prompt si pas en flag) |
| `bctl logout` | Supprime les tokens locaux |
| `bctl logout --all` | Invalide toutes les sessions (POST /auth/logout-all, JWT uniquement : échoue en local avec une clé API) |
| `bctl auth status` | Affiche account ID, plan, limites, méthode auth |
| `bctl auth rotate` | Rotate l'OSP (JWT-only), affiche le nouvel OSP |

### account

| Commande | Description |
|----------|-------------|
| `bctl account me` | Infos du compte (ID, plan, limites) |
| `bctl account usage` | Statistiques d'utilisation (triggers, events, RPM) |

### triggers

| Commande | Description |
|----------|-------------|
| `bctl triggers list` | Liste les triggers (name, id, event count, group) |
| `bctl triggers get <id>` | Détail d'un trigger |
| `bctl triggers create "<name>" [--color <hex>] [--description <desc>] [--tags <t1,t2>]` | Crée un trigger |
| `bctl triggers update <id> [--name <name>] [--group <id>] [--color <hex>] ...` | Met à jour un trigger (group assignment se fait ici). Voir "PATCH semantics" ci-dessous. |
| `bctl triggers delete <id> [--force]` | Supprime un trigger (confirmation interactive, `--force` pour skip) |
| `bctl triggers metadata <id>` | Affiche le schéma metadata découvert pour ce trigger |

Note : l'assignation à un groupe se fait via `triggers update --group <id>`, pas au create. C'est le comportement de l'API.

### PATCH semantics (update commands)

L'API utilise des double-pointer fields (`**string`) dans les DTOs update pour distinguer trois états :

| Flag CLI | Sémantique | JSON envoyé |
|----------|-----------|-------------|
| `--name "foo"` | Set la valeur | `{"name": "foo"}` |
| `--name ""` | Set explicitement à null | `{"name": null}` |
| Flag omis | Pas de changement | Champ absent du JSON |

Ce pattern s'applique à tous les champs optionnels dans `triggers update` et `groups update`. Le CLI doit mapper ses flags Cobra avec cette logique tri-state :
- Flag présent avec valeur → set
- Flag présent sans valeur (ou valeur vide) → null
- Flag absent → omis du payload

Implémentation : utiliser `cmd.Flags().Changed("name")` pour détecter si le flag a été passé, puis vérifier la valeur pour distinguer set vs null.

### events

| Commande | Description |
|----------|-------------|
| `bctl events send <trigger-id> [--meta key=value...]` | Envoie un event |
| `bctl events send <trigger-id> --batch <file.json>` | Envoie un batch depuis un fichier |
| `bctl events list <trigger-id> [--from <time>] [--to <time>] [--filter <json>] [--sort asc\|desc] [--limit <n>] [--cursor <ts>]` | Liste les events (cursor-based) |
| `bctl events stats <trigger-id> [--from <time>] [--to <time>] [--interval <dur>] [--filter <json>] [--measure count\|sum:<key>]` | Stats agrégées avec buckets (somme d'une clé numérique avec `sum:<key>`) |

Format des temps : relatif (`now-1h`, `now-7d`) ou absolu (RFC3339). Même syntaxe que l'API.

Batch file schema :
```json
{
  "events": [
    { "metadata": { "source": "cli", "user_id": "abc" } },
    { "metadata": { "source": "cli", "user_id": "def" } }
  ]
}
```

### groups

| Commande | Description |
|----------|-------------|
| `bctl groups list` | Liste tous les groupes (name, color, icon, trigger count, total events) |
| `bctl groups get <id>` | Détail d'un groupe |
| `bctl groups create "<name>" --color <hex> --icon <icon>` | Crée un groupe (color et icon requis) |
| `bctl groups update <id> [--name <name>] [--color <hex>] [--icon <icon>]` | Met à jour un groupe |
| `bctl groups delete <id> [--force]` | Supprime un groupe |
| `bctl groups triggers <id>` | Liste les triggers d'un groupe |
| `bctl groups stats <id> [--from <time>] [--to <time>] [--interval <dur>]` | Stats agrégées du groupe |

### api-keys

| Commande | Description |
|----------|-------------|
| `bctl api-keys list` | Liste les API keys (name, scopes, created, last used) |
| `bctl api-keys create --name <name> --scopes <scopes>` | Crée une API key, affiche la clé une seule fois |
| `bctl api-keys revoke <id>` | Révoque une API key |

Format des scopes : `trigger:read:*,trigger:hit:*` — virgule-séparé, même format que l'API.

Note : les commandes api-keys requièrent une auth JWT. Les API keys ne peuvent pas gérer d'autres API keys.

### config

| Commande | Description |
|----------|-------------|
| `bctl config set <key> <value>` | Définit une valeur de config |
| `bctl config get <key>` | Lit une valeur |
| `bctl config list` | Affiche toute la config |

## Ownership model

Les triggers et groupes peuvent être possédés par un **account** (personnel) ou un **tenant** (équipe). En v1, le CLI opère sur les ressources du compte authentifié. Le support tenant (sélection de contexte, gestion des membres) est prévu en v2.

## Dépendances Go

| Package | Usage |
|---------|-------|
| `github.com/spf13/cobra` | CLI framework (déjà dans go.mod) |
| `github.com/mattn/go-isatty` | TTY detection |
| `github.com/olekukonenko/tablewriter` | Table output |
| `gopkg.in/yaml.v3` | Config file (déjà dans go.mod) |

Pas de nouvelle dépendance HTTP — `net/http` standard suffit. Les DTOs viennent du module existant.

## Hors scope v1

- Streaming SSE (`bctl events watch`) — v2
- Sharing / invitations — v2
- Tenant management (create, invite members, switch context) — v2
- Shell completion (`bctl completion bash/zsh/fish`) — v2
- `bctl version` avec check de mise à jour — v2
- Man pages / documentation intégrée — v2
- Public trigger endpoints (lecture sans auth) — v2
