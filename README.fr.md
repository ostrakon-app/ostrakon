<div align="center">

<picture>
  <source media="(prefers-color-scheme: dark)" srcset="./.github/assets/ostrakon-symbol-dark.svg">
  <img src="./.github/assets/ostrakon-symbol-light.svg" alt="Ostrakon" width="96">
</picture>

# Ostrakon

Suivi d'événements et de compteurs. Tu crées des triggers, tu leur envoies des événements en HTTP,
tu lis les totaux et les répartitions, tu les suis en direct.

[![CI](https://img.shields.io/github/actions/workflow/status/ostrakon-app/ostrakon/ci.yml?branch=main&style=flat&label=CI)](https://github.com/ostrakon-app/ostrakon/actions/workflows/ci.yml)
[![Release](https://img.shields.io/github/v/release/ostrakon-app/ostrakon?style=flat)](https://github.com/ostrakon-app/ostrakon/releases)
[![License: AGPL-3.0](https://img.shields.io/badge/license-AGPL--3.0-blue?style=flat)](./LICENSE)
[![Go version](https://img.shields.io/github/go-mod/go-version/ostrakon-app/ostrakon?filename=api/go.mod&style=flat)](./api/go.mod)
[![Docs](https://img.shields.io/badge/docs-docs.ostrakon.dev-blue?style=flat)](https://docs.ostrakon.dev)

[Docs](https://docs.ostrakon.dev/fr/) · [Installation](#installation) · [Releases](https://github.com/ostrakon-app/ostrakon/releases) · [English version](./README.md)

</div>

> [!NOTE]
> Statut : early. L'API et l'app web fonctionnent, l'auteur s'en sert tous les jours. Le self-host
> marche avec les images publiées sur ghcr.io, ou depuis un clone du repo (voir
> [Installation](#installation)).

## Contenu du repo

| Chemin | Contenu |
|--------|---------|
| `api/` | Backend Go : Fiber, PostgreSQL avec TimescaleDB, Redis, Server-Sent Events pour le temps réel |
| `web/` | Frontend React et TypeScript, build avec Vite |
| `docker/` | Fichiers Compose et configs de conteneurs |
| `docs/` | Guides, référence API, architecture, configuration |

L'authentification passe par un nom d'utilisateur, un email et un mot de passe (haché avec
Argon2id), avec des tokens JWT et une rotation des refresh tokens.

> [!IMPORTANT]
> Il n'y a pas de serveur SMTP ni de réinitialisation de mot de passe par email. En self-host, un
> administrateur peut réinitialiser les identifiants d'un compte depuis l'hôte avec
> `ostrakon-api set-credentials`. Détails :
> [docs.ostrakon.dev/fr/guides/authentication](https://docs.ostrakon.dev/fr/guides/authentication/).

Les scripts et les agents utilisent des clés d'API à permissions ciblées
(`ressource:action:cible`, par exemple `trigger:read:*`).

## Installation

Il n'y a pas d'offre hébergée : tu fais tourner ta propre instance.

### Self-host

L'édition communautaire tourne avec Docker Compose. Les documents liés dans cette section sont en
anglais. La stack est dans
[`deploy/selfhost`](./deploy/selfhost/README.md) : API, app web derrière Caddy,
PostgreSQL avec TimescaleDB et Redis, configurés par un seul fichier `.env`.

```bash
git clone https://github.com/ostrakon-app/ostrakon.git
cd ostrakon/deploy/selfhost
cp .env.example .env     # remplis les deux secrets
docker compose up -d     # télécharge ghcr.io/ostrakon-app/{api,web}
```

La stack télécharge les images publiées (`OSTRAKON_VERSION` dans `.env` choisit le tag, par exemple
`v0.9.0`). Pour les construire depuis le clone, voir le
[README self-host](./deploy/selfhost/README.md#install).

> [!WARNING]
> Le premier compte créé sur une instance vide devient admin : crée-le avant d'exposer l'instance.

Détails dans le [README self-host](./deploy/selfhost/README.md).

Chaque réglage est une variable d'environnement `OSTRAKON_*`, voir
[docs/configuration.md](./docs/configuration.md). Pour développer, `make dev` lance une
stack avec hot reload (web sur :5173, API sur :3001).

### Édition communautaire

L'édition communautaire est celle par défaut : l'API avec les limites de plan et les
quotas désactivés. Détails :
[docs/features/editions.md](./docs/features/editions.md).

## CLI

`ostra` est le client terminal de la même API, dans son propre repo :
[ostrakon-app/ostra](https://github.com/ostrakon-app/ostra). Publié depuis son propre repo :
installe-le avec le script d'installation ou un binaire de release, voir le [guide CLI](https://docs.ostrakon.dev/fr/guides/cli/).

## Documentation

Point d'entrée : [docs/index.md](./docs/index.md) (en anglais). La configuration et l'architecture
n'existent qu'en anglais. Guides disponibles en français :

- [Démarrage](https://docs.ostrakon.dev/fr/guides/getting-started/)
- [Authentification](https://docs.ostrakon.dev/fr/guides/authentication/)
- [Clés d'API](https://docs.ostrakon.dev/fr/guides/api-keys/)
- [Événements en temps réel](https://docs.ostrakon.dev/fr/guides/events/)
- [Dépannage](https://docs.ostrakon.dev/fr/guides/troubleshooting/)

La référence API est servie sur `/swagger/` d'un serveur lancé, et générée dans
[docs/openapi.json](./docs/openapi.json).

## Repos liés

- [ostrakon-app/ostra](https://github.com/ostrakon-app/ostra) : la CLI
- [ostrakon-app/claude-code-plugin](https://github.com/ostrakon-app/claude-code-plugin) : plugin Claude Code

## Contribuer

[CONTRIBUTING.md](./CONTRIBUTING.md) (en anglais). Failles de sécurité : [SECURITY.md](./SECURITY.md).

## Licence

AGPL-3.0, voir [LICENSE](./LICENSE). La CLI `ostra` est sous licence MIT, dans son propre repo.
