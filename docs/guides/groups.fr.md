# Groupes de triggers

Les groupes permettent d'organiser vos triggers en catégories logiques.

## Pourquoi utiliser des groupes

- **Organisation** — regrouper des triggers par projet, équipe, ou environnement
- **Visibilité** — filtrer le dashboard par groupe
- **Vue d'ensemble** — statistiques et répartition géographique cumulées sur tout le groupe

Un groupe n'a pas d'accès propre : le partage se fait trigger par trigger (voir [Triggers & Events](/docs/guides/triggers)).

Un groupe peut aussi appartenir à une organisation (voir [Organisations (Tenants)](/docs/guides/tenants)) : choisissez l'**Espace de travail** à la création, ou envoyez `"owner": "tenant:<id>"` via l'API. Chaque groupe a un onglet **Aperçu** où vous épinglez des graphiques enregistrés (voir [Panes](/docs/guides/panes)).

## Créer un groupe

### Via l'interface web

1. Dans le sélecteur de groupe, choisissez **Créer un nouveau groupe...**
2. Donnez un nom, une couleur et une icône
3. Validez avec **Créer le groupe**, puis ajoutez les triggers depuis les paramètres du groupe

### Via l'API

Un groupe a un `name`, une `color` (hex, ex. `#3B82F6`) et une `icon` (nom d'icône), tous trois requis. Il n'y a pas de champ `description`.

```bash
curl -X POST https://ostrakon.example.com/api/v1/groups \
  -H "Authorization: Bearer VOTRE_TOKEN" \
  -H "Content-Type: application/json" \
  -d '{
    "name": "Production",
    "color": "#3B82F6",
    "icon": "server"
  }'
```

La réponse contient l'`id` du groupe, avec `trigger_count` et `total_events`. Avec une clé API, créer demande le scope `group:manage`, lire `group:read` (voir [API Keys](/docs/guides/api-keys)).

## Ajouter des triggers à un groupe

Pour ajouter un trigger à un groupe, éditez les paramètres du trigger et sélectionnez le groupe depuis la liste déroulante.

```bash
curl -X PATCH https://ostrakon.example.com/api/v1/triggers/{triggerId} \
  -H "Authorization: Bearer VOTRE_TOKEN" \
  -H "Content-Type: application/json" \
  -d '{
    "group_id": "group-uuid"
  }'
```

`GET /groups/{id}/triggers` liste les triggers du groupe, `GET /groups/{id}/stats` leurs statistiques cumulées et `GET /groups/{id}/geo` leur répartition géographique.

## Filtrer par groupe

Dans le dashboard, utilisez le sélecteur de groupe en haut à gauche pour filtrer les triggers affichés.

## Bonnes pratiques

- Un trigger appartient à un seul groupe à la fois
- Créez des groupes par environnement (`dev`, `staging`, `production`)
- Utilisez des noms courts et descriptifs
