# Panes

Un pane est un graphique enregistré. Il se place sur l'onglet **Aperçu** d'un trigger ou d'un groupe et affiche des chiffres exacts sur une période : events par pays, par heure, par clé de métadonnées, etc.

## Ce qu'est un pane

- Il est rattaché à **un trigger** ou à **un groupe**
- Il a un nom, une visualisation, une dimension (ce que vous comptez), une seconde dimension facultative, une période et une largeur
- Il appartient à **votre compte**. Les autres membres d'une organisation, ou les personnes avec qui un trigger est partagé, construisent leurs propres panes sur le même trigger. Personne ne voit les vôtres
- Lire et modifier les panes demande un JWT : une clé API n'y touche pas (voir [API Keys](/docs/guides/api-keys))
- Lire les chiffres d'un pane demande seulement un accès en lecture au trigger ou au groupe. Un lecteur d'une organisation peut aussi avoir des panes

Un pane de groupe compte ensemble les events de tous les triggers du groupe. Un pane de trigger compte ce trigger seul.

## Panes par défaut

La première fois que vous ouvrez l'onglet Aperçu (ou Explorer) d'un trigger ou d'un groupe que vous pouvez lire, Ostrakon crée quelques panes pour vous :

| Pane | Visualisation | Largeur |
|------|---------------|---------|
| Events by country | Carte | Pleine |
| When it happens | Carte de ponctuation | Demi |
| Events by `<field>` | Barres | Demi |
| `<field>` × `<other field>` | Carte de chaleur | Demi |

Les deux derniers n'existent que si le périmètre a des champs de métadonnées : le premier utilise le premier champ, le second les deux premiers. Un trigger propose ses champs par ordre alphabétique (échantillon de ses 1000 derniers events). Un groupe propose les champs partagés par le plus de ses triggers (les 10 premiers sont lus). Les champs qui commencent par `_` (ajoutés par le serveur) et les valeurs non scalaires sont ignorés.

Cela n'arrive qu'une fois par compte et par trigger ou groupe. Un pane supprimé ne revient jamais. Les noms des panes par défaut sont toujours en anglais.

## Créer un pane

### Depuis l'interface web

1. Ouvrez l'onglet **Explorer** d'un trigger ou d'un groupe
2. Choisissez quoi tracer :
   - **Afficher** : **Heure de la journée**, **Jour de la semaine**, **Pays**, ou l'une de vos clés de métadonnées
   - **Croiser avec** : une seconde dimension, ou **Aucun**
   - **Mesure** : le **Nombre** d'événements, ou la **Somme de** une clé de métadonnées numérique (affichée quand vos événements en portent une)
   - **En** : la visualisation
   - **Période** : **Suit la page**, ou une durée fixe `1h`, `6h`, `24h`, `7d` ou `30d`
   - **Nom** : facultatif, le pane reçoit un titre automatique sans lui
3. Le graphique se met à jour au fil des choix. Cliquez sur **Épingler** pour l'ajouter à l'Aperçu, en fin de liste

Les visualisations proposées dépendent des dimensions :

| Sélection | Visualisations |
|-----------|----------------|
| Une dimension | **Barres**, **Donut**, **Carte de ponctuation**, **Tableau**, **Ligne** |
| **Pays** seul | **Carte**, **Barres**, **Ligne**, **Donut**, **Tableau** |
| Avec **Croiser avec** | **Carte de chaleur**, **Barres empilées** |

Avec une somme, les chiffres sont la somme de la clé par valeur (pas des entiers), et la **Carte** n'est pas proposée : elle ne compte que des événements.

**Suit la page** signifie que le pane lit la période choisie en haut de la page. Une période fixe reste la même quoi qu'affiche la page, et la carte porte un badge du type `24h · fixe`.

L'interface web ne sait pas filtrer un pane sur des valeurs de métadonnées. Un pane dont les `filters` ont été posés via l'API les conserve quand vous le modifiez.

### Via l'API

```bash
curl -X POST https://ostrakon.example.com/api/v1/panes \
  -H "Authorization: Bearer TOKEN" \
  -H "Content-Type: application/json" \
  -d '{
    "scope_type": "trigger",
    "scope_id": "{triggerId}",
    "name": "Signups by plan",
    "config": {
      "viz": "donut",
      "dimension": "plan",
      "interval": "1d"
    }
  }'
```

`scope_type` vaut `trigger` ou `group`. Dans `config`, `viz`, `dimension` et `interval` sont requis.

| Champ | Valeurs |
|-------|---------|
| `viz` | `heatmap`, `punchcard`, `map`, `bars`, `donut`, `cols`, `line`, `table`, `stack` |
| `dimension`, `cross` | `hour`, `weekday`, `@country` ou une clé de métadonnées (128 caractères max) |
| `range` | `1h`, `6h`, `24h`, `7d`, `30d`, ou absent pour suivre la page |
| `interval` | `1m`, `5m`, `30m`, `1h`, `6h`, `1d` |
| `measure` | `count` (par défaut, ou absent) ou `sum:<clé de métadonnées>` (128 caractères max) |
| `filters` | Un objet, sur 3 niveaux de profondeur au plus |

Le nom est requis (100 caractères max), l'ensemble de `config` doit rester sous 16 Ko. Une `400` nomme la partie invalide, `403` signifie que vous ne pouvez pas lire le trigger ou le groupe. L'interface web choisit l'`interval` d'après la période de la page au moment d'épingler et affiche `cols` comme des barres.

`GET /triggers/{id}/panes` et `GET /groups/{id}/panes` listent vos panes d'un périmètre, `GET /panes` tous vos panes (modifiés le plus récemment d'abord).

## Modifier un pane

Sur l'Aperçu, chaque carte propose :

- une poignée pour réordonner, qui répond aussi aux flèches du clavier quand elle a le focus
- **Modifier dans Explorer** (ou **Ouvrir**), qui ouvre l'onglet Explorer sur ce pane
- **Pleine largeur** / **Demi-largeur**, pour passer de la moitié à toute la ligne
- **Supprimer le pane**

Dans Explorer, un pane en cours de modification affiche **Modification : <nom>**. Changez les dimensions, la visualisation, la période ou le nom, puis cliquez sur **Mettre à jour le pane**. **Annuler** abandonne les changements, **Supprimer** retire le pane.

Via l'API, `PATCH /panes/{id}` accepte `name`, `config` et `width` (`half` ou `full`, `400` sinon), seuls les champs envoyés changent. `DELETE /panes/{id}` répond `204`.

## Disposition

L'Aperçu a deux colonnes sur grand écran. Un pane prend une demi-ligne ou une ligne entière. La carte démarre en pleine largeur, tous les autres panes démarrent en demi-largeur.

L'ordre et la largeur sont enregistrés au fil des changements. Sur un écran étroit la grille n'a qu'une colonne : chaque pane est en pleine largeur, l'ordre est conservé et le bouton de largeur est masqué.

```bash
curl -X PUT https://ostrakon.example.com/api/v1/triggers/{triggerId}/panes/order \
  -H "Authorization: Bearer TOKEN" \
  -H "Content-Type: application/json" \
  -d '{"pane_ids": ["{paneId1}", "{paneId2}"]}'
```

`PUT /groups/{id}/panes/order` fait de même pour un groupe. Envoyez les ids dans leur nouvel ordre (de 1 à 100, sans doublon), chaque id doit être l'un de vos panes sur ce périmètre sinon rien n'est écrit (`404`). La réponse liste les panes du périmètre dans leur nouvel ordre.

## Répartition

Les chiffres d'un pane sont exacts sur toute la période, pas un échantillon d'events récents. Ils viennent de `GET /events/breakdown`, qui compte les events selon une dimension, ou deux avec `cross` :

```bash
curl "https://ostrakon.example.com/api/v1/events/breakdown?trigger_ids={triggerId}&dimension=weekday&cross=hour&tz=Europe/Paris" \
  -H "Authorization: Bearer TOKEN"
```

| Paramètre | Signification |
|-----------|---------------|
| `dimension` | Requis : `hour` (0 à 23), `weekday` (1 lundi à 7 dimanche), `@country` ou une clé de métadonnées |
| `cross` | Seconde dimension facultative |
| `tz` | Fuseau IANA pour `hour` et `weekday`, `UTC` par défaut |
| `from`, `to` | Période, de `now-1h` à `now` par défaut, bornée aux 30 derniers jours |
| `filter` | Filtre JSON sur les métadonnées |
| `limit` | Valeurs gardées par dimension de métadonnées, 20 par défaut, 50 au plus |
| `measure` | `count` (par défaut) ou `sum:<clé de métadonnées>` : la somme d'une clé numérique au lieu du nombre d'événements |

Le périmètre est exactement l'un de `owner`, `scope=all`, `group_id` ou `trigger_ids` (mêmes règles que `GET /events`). Cet endpoint accepte aussi une clé API, avec `trigger:stats` sur chaque trigger (voir [API Keys](/docs/guides/api-keys)).

Sans `cross`, vous obtenez `buckets` (`key`, `count`) et `total`. Avec `cross`, vous obtenez `pairs` (`key`, `cross_key`, `count`) : la carte de ponctuation est `weekday` croisé avec `hour`. Quand le périmètre contient trop de triggers, l'interface web affiche un badge **Partiel** sur le pane.

Avec `measure=sum:<clé>`, chaque bucket et chaque paire porte aussi `value` (la somme), `count` est le nombre d'événements additionnés, et la réponse contient `total_value`. Seuls les événements dont la clé est un nombre JSON sont additionnés : une clé absente, une chaîne ou `null` est ignorée. Les valeurs arrivent triées par somme décroissante. Une mesure invalide (clé vide, préfixe inconnu) donne une `400` avec un `message`. Par exemple, le coût par ticket sur 7 jours :

```bash
curl "https://ostrakon.example.com/api/v1/events/breakdown?trigger_ids={triggerId}&dimension=ticket&measure=sum:cost_usd&from=now-168h" \
  -H "Authorization: Bearer TOKEN"
```

Les clés serveur (commençant par `_`, et `@country`) ne s'utilisent pas sur un trigger que vous ne lisez que par sa visibilité publique : la réponse est `400`.

## Panes, triggers et groupes

- Un pane vit sur un trigger ou un groupe, et s'affiche sur l'onglet Aperçu de ce trigger ou groupe. L'app n'a pas de page globale des panes
- Un pane de groupe agrège ses triggers : ajoutez ou retirez des triggers dans le groupe (voir [Groups](/docs/guides/groups)) et le pane suit
- Un pane sur un trigger d'une organisation fonctionne pareil, avec votre propre copie par membre (voir [Organisations (Tenants)](/docs/guides/tenants))
- Les events viennent des mêmes données que les autres vues (voir [Triggers & Events](/docs/guides/triggers))
- Supprimer un trigger ou un groupe supprime les panes qui le ciblent, pour tous les membres qui en avaient un, dans la même opération (valable aussi pour les triggers et groupes d'une organisation)

## Depuis le terminal

`ostra panes` liste, crée, modifie et supprime des panes depuis le terminal, avec une session de connexion (voir [CLI (ostra)](/docs/guides/cli)).
