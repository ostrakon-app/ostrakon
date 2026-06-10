# Dashboard — Grille unifiée Groups + Triggers

**Date:** 2026-04-14
**Status:** Approved (post-review v2)
**Scope:** Dashboard page — fusionner les sections Groups et Triggers

## Contexte

Le dashboard affiche actuellement deux sections séparées : "Groups" (si des groupes existent, avec un bouton "+ New Group") puis "Triggers" (uniquement les triggers sans groupe). Les utilisateurs veulent voir tout au même endroit, pouvoir filtrer par type et trier par différents critères.

## Changements

### Barre de chips

Deux sets de pills au-dessus de la grille :

```
[All] [Groups] [Triggers]                    [Recent] [Most active] [Name]
```

- **Filtres (gauche)** — un seul actif, défaut `All`
  - `All` : GroupCards + TriggerCards
  - `Groups` : GroupCards uniquement
  - `Triggers` : TriggerCards uniquement
- **Tri (droite)** — un seul actif, défaut `Recent`
  - `Recent` : `createdAt` desc
  - `Most active` : `totalEvents` desc
  - `Name` : alphabétique asc

Le compteur affiché montre le nombre d'items visibles après filtre (pas "Triggers (N)" — juste le nombre à côté des chips ou dans le titre de section).

Les chips sont **masqués** quand la grille est vide (0 groups, 0 triggers).

### Grille unifiée

Même layout responsive qu'aujourd'hui : `grid-cols-1 sm:grid-cols-2 lg:grid-cols-3 gap-4`.

Les GroupCards et TriggerCards cohabitent dans la même grille. L'ordre dépend du chip de tri actif. Le filtre détermine quels types sont visibles.

### Liste fusionnée — tagged union

Le view model expose une liste fusionnée typée pour que le renderer sache quel card afficher :

```typescript
type DashboardItem =
  | { type: 'group'; data: Group }
  | { type: 'trigger'; data: TriggerWithStats }
```

Le tri et le filtre opèrent sur cette liste. Le renderer fait un switch sur `item.type` pour rendre `GroupCard` ou `TriggerCard`.

Pour le tri cross-type, les champs communs sont :
- `totalEvents` : `Group.totalEvents` et `TriggerWithStats.totalEvents` (les deux existent déjà côté API)
- `createdAt` : `Group.createdAt` et `TriggerWithStats.createdAt` (vérifier que les deux sont exposés dans la couche présentation — les ajouter au mapping si absent)
- `name` : `Group.name` et `TriggerWithStats.name`

### Card "+" avec dropdown

Le dernier item de la grille est le card "+" (même style dashed qu'actuellement). Au clic, un menu contextuel apparaît :

```
┌──────────────────┐
│ ⚡ New Trigger    │
│ 📁 New Group     │
└──────────────────┘
```

- "New Trigger" ouvre le modal de création trigger (défini dans `CreateTriggerPage.tsx`, pas un `CreateTriggerModal` standalone)
- "New Group" ouvre `CreateGroupModal`
- Si la limite de triggers est atteinte, "New Trigger" est grisé — nécessite de lire les limites du compte (`useDashboardViewModel` doit exposer `maxTriggers` et le count actuel)

Le dropdown se ferme au clic outside ou Escape.

**Note :** ce card "+" **remplace** l'ancien bouton "+ New Group" qui existait dans la section Groups séparée. Le header button "+ New trigger" en haut à droite reste inchangé (raccourci rapide).

### Composants touchés

| Fichier | Changement |
|---------|-----------|
| `pages/dashboard/DashboardPage.tsx` | Supprimer les deux sections séparées (Groups + Triggers). Une seule grille avec filter chips + sort chips. State local pour `filter` et `sort`. Remplacer le card "Create New Trigger" par un card "+" avec dropdown. |
| `viewModels/useDashboardViewModel.ts` | Ne plus filtrer `!t.groupId` sur les triggers. Retourner tous les triggers + tous les groupes. Exposer une liste fusionnée `DashboardItem[]` triable. Exposer les limites du compte pour le grisage du "New Trigger". |

### Composants inchangés

- `GroupCard.tsx` — aucune modification
- `TriggerCard.tsx` — aucune modification
- `CreateTriggerPage.tsx` (contient le modal de création) — aucune modification
- `CreateGroupModal.tsx` — aucune modification
- Stats row (All-Time Events, Events Recent, Most Active Trigger) — inchangée
- Header "+ New trigger" button — reste tel quel
- SSE bubble — inchangée

### Comportement

- **État vide (0 groups, 0 triggers)** : seul le card "+" est visible dans la grille, les chips sont masqués
- **Un seul type** : les chips sont visibles mais "All" est identique au type existant
- **Filter + Sort** : le filtre s'applique d'abord, puis le tri. Les chips persistent dans le state local (pas de persistence URL ou localStorage)
