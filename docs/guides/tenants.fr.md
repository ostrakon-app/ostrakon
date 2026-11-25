# Organisations (Tenants)

Une organisation permet à plusieurs personnes de partager des triggers et des groupes. L'app parle d'**organisation**, l'API de **tenant** (`/tenants`). C'est la même chose.

## Ce qu'est une organisation

- Elle possède des triggers et des groupes, à côté de ceux de votre compte personnel
- Chaque membre a un **rôle** qui décide de ce qu'il peut faire
- Elle a un nom, un `slug` unique, une description facultative et une couleur facultative
- Elle a son propre plan, `free` à la création, et la limite de triggers suit ce plan

Une organisation ne partage rien avec l'extérieur par elle-même : ses triggers sont privés tant que vous n'en rendez pas un public, comme pour un trigger personnel (voir [Triggers & Events](/docs/guides/triggers)).

## Créer une organisation

### Depuis l'interface web

1. Ouvrez **Organisations** dans la barre latérale
2. Saisissez le nom dans **Nom de la nouvelle organisation**, puis cliquez sur **Créer**
3. Vous arrivez sur la page de l'organisation. La description et la couleur se modifient dans **Paramètres**

L'interface web envoie le nom seul : le slug en est déduit.

### Via l'API

`name` est requis. `slug` (3 à 50 caractères : minuscules, chiffres et tirets), `description` et `color` (hex, `#rrggbb`) sont facultatifs. Sans `slug`, il est généré depuis le nom.

```bash
curl -X POST https://ostrakon.example.com/api/v1/tenants \
  -H "Authorization: Bearer TOKEN" \
  -H "Content-Type: application/json" \
  -d '{
    "name": "Acme",
    "slug": "acme",
    "color": "#6366f1"
  }'
```

La réponse est `201` et contient l'`id` du tenant. Vous en devenez le **propriétaire**.

| Code | Signification |
|------|---------------|
| `400` | `name` manquant, `slug` invalide ou `color` invalide |
| `403` | Vous avez atteint le nombre d'organisations autorisé par votre plan (`limit_reached`) |
| `409` | Ce `slug` existe déjà (`slug_exists`) |

`GET /tenants` liste les organisations dont vous êtes membre, chacune avec votre `role`. `GET /tenants/{id}` en renvoie une, `PATCH /tenants/{id}` modifie `name`, `description` et `color`.

## Rôles

| Capacité | Propriétaire | Admin | Membre | Lecteur |
|----------|--------------|-------|--------|---------|
| Voir l'organisation, ses triggers et ses membres | Oui | Oui | Oui | Oui |
| Envoyer des events | Oui | Oui | Oui | Non |
| Créer, modifier et supprimer des triggers et des groupes | Oui | Oui | Oui | Non |
| Modifier les paramètres de l'organisation | Oui | Oui | Non | Non |
| Inviter, changer les rôles, retirer des membres | Oui | Oui | Non | Non |
| Transférer un trigger vers ou depuis l'organisation | Oui | Oui | Non | Non |
| Supprimer l'organisation | Oui | Non | Non | Non |

Le propriétaire est le compte qui a créé l'organisation. Il n'y en a qu'un : personne ne peut être promu propriétaire, son rôle ne se change pas et il ne peut pas être retiré. Aucun endpoint ne transmet la propriété à quelqu'un d'autre.

Les admins gèrent uniquement les membres et les lecteurs. Seul le propriétaire peut promouvoir, rétrograder, retirer ou inviter un admin.

## Membres

Ouvrez la page de l'organisation, onglet **Membres**.

- Tout le monde voit la liste : membre, rôle et date d'arrivée
- Les propriétaires et les admins changent un rôle avec le sélecteur de la ligne, et retirent un membre avec l'icône de retrait
- Vous ne pouvez pas changer votre propre rôle ni vous retirer ici : utilisez **Quitter l'organisation** (plus bas)
- Chaque membre affiche son nom d'affichage quand il en a défini un (paramètres du compte, ou `ostra account set-name`), avec l'identifiant de compte complet et un bouton de copie en dessous. Sans nom, l'identifiant complet est tout ce que vous avez
- L'API renvoie `display_name` à côté de l'`account_id`, uniquement aux membres de l'organisation, jamais un email. Les noms ne sont pas uniques : deux membres peuvent partager le même, l'identifiant les distingue

```bash
curl https://ostrakon.example.com/api/v1/tenants/{tenantId}/members \
  -H "Authorization: Bearer TOKEN"
```

Pour changer un rôle, `PATCH /tenants/{id}/members/{mid}` avec `{"role": "viewer"}` (`admin`, `member` ou `viewer`). `DELETE /tenants/{id}/members/{mid}` retire un membre, `mid` étant l'`id` du membre dans la liste, pas l'`account_id`.

Un membre retiré perd l'accès immédiatement, et ses flux en direct ouverts sur cette organisation sont fermés.

### Quitter une organisation

Onglet **Paramètres**, **Votre adhésion**, **Quitter l'organisation**. L'équivalent API est `POST /tenants/{id}/leave`. Le propriétaire ne peut pas quitter : il supprime l'organisation.

## Inviter des personnes

Ostrakon n'envoie pas d'emails. Une invitation est un **lien** que vous transmettez vous-même.

1. Onglet **Invitations** (propriétaires et admins uniquement)
2. Choisissez le **Rôle** et l'expiration (**Expire dans 1 jour**, **Expire dans 7 jours** ou **Expire dans 30 jours**)
3. Cliquez sur **Créer un lien d'invitation**, puis **Copier le lien**

Le lien complet n'est affiché qu'une fois, à la création. Ensuite la liste n'affiche qu'un aperçu du token, et le bouton de copie reste désactivé.

Le lien ouvre `/#/invitations/<token>` dans l'app. La personne se connecte d'abord (s'inscrire tient en une étape : `POST /auth/register` crée un compte et renvoie le mot de passe pour se connecter), puis vérifie l'organisation, le rôle et l'expiration, et voit qui l'a invitée si vous avez défini un nom d'affichage (`inviter_display_name` dans l'aperçu, rien d'autre sur votre compte), puis clique sur **Accepter l'invitation**.

- Un lien ne sert qu'à une seule personne, et jusqu'à son expiration (7 jours par défaut)
- Quiconque détient le lien peut l'accepter : transmettez-le par un canal de confiance
- **Révoquer l'invitation** arrête un lien non utilisé. Celui qui a déjà accepté garde son accès
- Une invitation cesse de fonctionner si la personne qui l'a créée est rétrogradée ou retirée de l'organisation, ou ne peut plus accorder ce rôle
- Le rôle propriétaire ne s'invite pas, et un admin ne peut pas inviter un autre admin
- Les invitations expirées restent dans la liste avec le statut **Expiré**

Le même flux via l'API :

```bash
# Create the invitation (owner or admin), expires_in is in hours
curl -X POST https://ostrakon.example.com/api/v1/tenants/{tenantId}/invitations \
  -H "Authorization: Bearer TOKEN" \
  -H "Content-Type: application/json" \
  -d '{"role": "member", "expires_in": 168}'

# Preview it (needs a logged-in account)
curl https://ostrakon.example.com/api/v1/tenants/invitations/{token} \
  -H "Authorization: Bearer TOKEN"

# Accept it
curl -X POST https://ostrakon.example.com/api/v1/tenants/invitations/{token}/accept \
  -H "Authorization: Bearer TOKEN"
```

`role` vaut `member` par défaut, `expires_in` vaut `168`. La réponse de création contient le `token` complet ; `GET /tenants/{id}/invitations` ne renvoie que `token_preview`. `DELETE /tenants/{id}/invitations/{iid}` en révoque une.

| Code | Signification (aperçu et acceptation) |
|------|---------------------------------------|
| `404` | Invitation inconnue |
| `410` | Invitation expirée (`expired`) ou déjà utilisée (`already_used`) |
| `409` | Vous êtes déjà membre (acceptation uniquement) |

C'est différent du partage d'un trigger avec une personne, qui ne la rend membre de rien (voir [Triggers & Events](/docs/guides/triggers)).

## Travailler dans une organisation

### Espaces de travail

Le sélecteur d'espace de travail de la barre latérale filtre ce que vous voyez : **Tous les espaces**, **Personnel**, ou une organisation. Sur la page d'une organisation, **Basculer sur cet espace de travail** fait la même chose. Un compte membre d'une organisation démarre sur **Tous les espaces**.

### Créer des triggers et des groupes dans une organisation

Les formulaires de création ont un champ **Espace de travail** : choisissez l'organisation. Les lecteurs ne peuvent pas créer. Dans l'API, `owner` vaut `"personal"` ou `"tenant:<id>"` :

```bash
curl -X POST https://ostrakon.example.com/api/v1/triggers \
  -H "Authorization: Bearer TOKEN" \
  -H "Content-Type: application/json" \
  -d '{
    "name": "Signups",
    "owner": "tenant:{tenantId}"
  }'
```

`POST /groups` prend le même champ `owner`, et `GET /triggers` et `GET /groups` acceptent `?owner=personal`, `?owner=tenant:{tenantId}` ou `?owner=all`. Les noms sont uniques par propriétaire : deux organisations (ou une organisation et votre compte) peuvent chacune avoir un trigger du même nom.

### Déplacer un trigger vers ou depuis une organisation

Dans les **Paramètres** du trigger, la section **Propriété** le transfère vers une organisation ou vers un compte. Propriétaires et admins uniquement, avec un JWT (voir [Triggers & Events](/docs/guides/triggers)). Le trigger devient privé et quitte son groupe.

### Groupes et panes

Les groupes d'une organisation fonctionnent comme les groupes personnels (voir [Groups](/docs/guides/groups)). Les panes restent personnels à chaque membre (voir [Panes](/docs/guides/panes)).

## Clés API et scopes

Une clé API appartient à votre compte. Pour une organisation elle doit passer deux contrôles : le **scope** de la clé et votre **rôle** dans l'organisation. Le scope ne peut que restreindre ce que votre rôle permet, jamais l'élargir.

| Scope | Ouvre |
|-------|-------|
| `tenant:read:*` ou `tenant:read:<id>` | Lister et lire les organisations, lister les membres, quitter, lister les triggers et groupes de l'organisation |
| `tenant:write:<id>` | Modifier l'organisation, y créer des triggers et des groupes (inclut `read`) |
| `tenant:delete:<id>` | Supprimer l'organisation (inclut `write` et `read`) |
| `tenant:admin:*` ou `tenant:admin:<id>` | Créer des organisations, gérer membres et invitations (inclut tout ce qui précède) |

Notes :

- Créer une organisation demande `tenant:admin:*`, lister demande `tenant:read:*`
- Modifier ou gérer un trigger d'une organisation demande aussi `trigger:manage` et `tenant:write` sur cette organisation
- Les scopes `tenant:member:*` peuvent être mis sur une clé, mais aucune route ne les vérifie
- Les transferts et les sessions du compte demandent un JWT, pas une clé (voir [API Keys](/docs/guides/api-keys))

## Limites

| Plan | Organisations que vous pouvez créer | Triggers dans une organisation |
|------|-------------------------------------|--------------------------------|
| Free | 1 | 5 |
| Premium | 10 | 100 |
| Enterprise | 50 | 500 |

La première colonne est le plan de votre compte et compte les organisations dont vous êtes propriétaire. La seconde est le plan de l'organisation, `free` à la création. Créer un trigger au-delà de la limite répond `403`.

À savoir aussi :

- Les triggers créés dans une organisation ne comptent pas dans la limite de triggers personnelle de leur auteur
- La durée de vie par défaut d'une invitation est de 7 jours
- Un compte propriétaire d'une organisation partagée avec d'autres membres ne peut pas être supprimé (`409`) : supprimez ou videz d'abord l'organisation

## Supprimer une organisation

Onglet **Paramètres**, **Zone de danger**, **Supprimer l'organisation** (propriétaire uniquement).

- L'interface web déplace les triggers de l'organisation vers votre compte personnel, privés et hors de tout groupe. Si l'un porte le même nom qu'un trigger que vous avez déjà, la fenêtre liste les noms : renommez-les et réessayez, rien n'est modifié entre-temps
- Les membres, les invitations et les groupes de l'organisation (avec leurs panes) sont supprimés
- Via l'API, `DELETE /tenants/{id}` sans corps supprime les triggers **avec leurs events**. Envoyez `{"transfer_triggers": true}` pour les conserver. La réponse est `204`

> **Attention** : supprimer une organisation via l'API sans `transfer_triggers` efface ses triggers et leurs events.

## Depuis le terminal

`ostra tenants` crée, modifie et supprime des organisations et gère leurs membres et leurs invitations depuis le terminal (voir [CLI (ostra)](/docs/guides/cli)).
