# Trigger Groups

Les groupes permettent d'organiser vos triggers en catégories logiques.

## Pourquoi utiliser des groupes

- **Organisation** — regrouper des triggers par projet, équipe, ou environnement
- **Visibilité** — filtrer le dashboard par groupe
- **Délégation** — partager un groupe entier plutôt que trigger par trigger

## Créer un groupe

### Via l'interface web

1. Dans le dashboard, cliquez sur **Create Group**
2. Donnez un nom et une description
3. Sélectionnez les triggers à inclure

### Via l'API

```bash
curl -X POST https://api.becounted.io/api/v1/groups \
  -H "Authorization: Bearer VOTRE_TOKEN" \
  -H "Content-Type: application/json" \
  -d '{
    "name": "Production",
    "description": "Triggers de production"
  }'
```

## Ajouter des triggers à un groupe

Pour ajouter un trigger a un groupe, editez les parametres du trigger et selectionnez le groupe depuis la liste deroulante.

```bash
curl -X PATCH https://api.becounted.io/api/v1/triggers/{triggerId} \
  -H "Authorization: Bearer VOTRE_TOKEN" \
  -H "Content-Type: application/json" \
  -d '{
    "group_id": "uuid-du-groupe"
  }'
```

## Filtrer par groupe

Dans le dashboard, utilisez le sélecteur de groupe en haut à gauche pour filtrer les triggers affichés.

## Bonnes pratiques

- Un trigger appartient à un seul groupe à la fois
- Créez des groupes par environnement (`dev`, `staging`, `production`)
- Utilisez des noms courts et descriptifs
