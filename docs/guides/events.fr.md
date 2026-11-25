# Événements en temps réel

Ostrakon supporte le streaming d'événements en temps réel via Server-Sent Events (SSE).

## Qu'est-ce que SSE ?

**Server-Sent Events** est une technologie qui permet au serveur d'envoyer des mises à jour au client via une connexion HTTP persistante. C'est plus simple que WebSockets et parfait pour les flux unidirectionnels.

## Messages nommés

Le serveur envoie des messages **nommés** (`event: <nom>`), pas des messages anonymes. Côté navigateur, `onmessage` ne se déclenche donc jamais : écoutez chaque nom avec `addEventListener`.

| Nom | Quand |
|-----|-------|
| `connected` | Une fois, à l'ouverture du stream |
| `event` | Des événements ont été enregistrés sur un trigger suivi |
| `heartbeat` | Toutes les 30 secondes, pour garder la connexion ouverte |

Vous pouvez le voir à la main avec `curl -N` :

```bash
curl -N https://ostrakon.example.com/api/v1/events/stream/{triggerId} \
  -H "X-API-Key: sk_votre_cle"
```

```
event: connected
data: {"type":"connected","client_id":"...","subscriptions":["<trigger id>"]}

event: event
data: {"id":"...","type":"batch_event","trigger_id":"<trigger id>","event_count":1,"event_time":"2024-01-15T10:30:00Z","source":{"type":"authenticated","account_id":"...","auth_type":"api_key"}}

event: heartbeat
data: {"type":"heartbeat","timestamp":"2024-01-15T10:30:30Z"}
```

## Se connecter au stream

### Stream public (sans auth)

Pour un trigger public, le `EventSource` natif suffit (par ID, ou par slug avec `/public/events/stream/trigger/{slug}`) :

```javascript
const eventSource = new EventSource(
  `https://ostrakon.example.com/api/v1/public/events/stream/${publicTriggerId}`
);

eventSource.addEventListener('connected', (e) => {
  console.log('Connected:', JSON.parse(e.data));
});

eventSource.addEventListener('event', (e) => {
  const message = JSON.parse(e.data);
  console.log('New events:', message.event_count ?? 1);
});

eventSource.addEventListener('heartbeat', () => {
  console.log('Connection alive');
});
```

### Streams authentifiés

`EventSource` ne peut pas envoyer de header, or les streams privés attendent `Authorization: Bearer <JWT>` ou `X-API-Key: <clé>`. Utilisez un client qui envoie des headers, par exemple [`@microsoft/fetch-event-source`](https://github.com/Azure/fetch-event-source) (celui de l'application web). Le nom du message arrive dans `msg.event` :

```javascript
import { fetchEventSource } from '@microsoft/fetch-event-source';

const controller = new AbortController();

fetchEventSource('https://ostrakon.example.com/api/v1/events/stream', {
  headers: { Authorization: `Bearer ${accessToken}` }, // or { 'X-API-Key': apiKey }
  signal: controller.signal,
  onmessage(msg) {
    const data = JSON.parse(msg.data);
    if (msg.event === 'connected') console.log('Subscribed to', data.subscriptions);
    if (msg.event === 'event') console.log('New events:', data.event_count ?? 1);
    // msg.event === 'heartbeat': nothing to do
  },
});

// Later: controller.abort();
```

Les routes :

| Route | Scope requis |
|-------|--------------|
| `GET /events/stream` : tous les triggers que vous pouvez lire | `trigger:stats:*` |
| `GET /events/stream/{triggerId}` : un trigger | `trigger:stats:<id>` |
| `GET /public/events/stream/{triggerId}` ou `/public/events/stream/trigger/{slug}` : trigger public | aucun |

Le scope est `trigger:stats` (et non `trigger:read`). Un JWT l'a d'office sur vos triggers.

## Contenu des messages

### connected

```json
{
  "type": "connected",
  "client_id": "9b2e3a52-...",
  "subscriptions": ["550e8400-e29b-41d4-a716-446655440000"]
}
```

`subscriptions` liste les triggers suivis par ce stream.

### event

Des événements ont été enregistrés. Les événements acceptés sont regroupés à l'écriture en base, par trigger et par source : le message courant est un `batch_event`, qui compte les événements sans les contenir.

```json
{
  "id": "e67fce20-fa9e-44eb-92c8-4339ba95d6d5",
  "type": "batch_event",
  "trigger_id": "550e8400-e29b-41d4-a716-446655440000",
  "event_count": 3,
  "event_time": "2024-01-15T10:30:00Z",
  "source": {
    "type": "authenticated",
    "account_id": "6605be92-7b3b-4693-a58a-dc4e5d332e46",
    "auth_type": "api_key"
  }
}
```

- `event_count` : nombre d'événements du lot, `event_time` : date du plus récent.
- `source.type` vaut `authenticated` ou `public`. `auth_type` (`jwt` ou `api_key`) et `account_id` ne sont présents que pour une source authentifiée.
- Pour lire les événements eux-mêmes, appelez `GET /triggers/{id}/events` après le message.
- Le protocole prévoit aussi un message `type: "event"` (un seul événement, avec son champ `metadata`, sans `event_count`) : traitez les deux types.

### heartbeat

Signal de maintien de connexion (toutes les 30 secondes) :

```json
{
  "type": "heartbeat",
  "timestamp": "2024-01-15T10:30:30Z"
}
```

Il n'existe pas de message `stats` : pour un total à jour, comptez les `event_count` reçus ou rappelez `GET /triggers/{id}/stats`.

## Suivre chaque événement (debug)

Par défaut un flux envoie des messages `batch_event` agrégés, ce que consomme l'application web. Pour voir les événements eux-mêmes, comme avec `tail -f`, ajoutez `?mode=events` aux routes authentifiées :

```bash
curl -N -H "X-API-Key: $KEY" \
  "https://ostrakon.example.com/api/v1/events/stream/{triggerId}?mode=events"
```

Chaque événement est une trame, avec son identifiant sur la ligne `id:` :

```text
id: 5d1c0c3e-8f0a-4a5c-9a52-2e6d3f1f7c11
event: event
data: {"id":"5d1c0c3e-8f0a-4a5c-9a52-2e6d3f1f7c11","type":"event","trigger_id":"550e8400-e29b-41d4-a716-446655440000","event_time":"2024-01-15T10:30:00Z","metadata":{"marker":"abc-123"},"source":{"type":"public"}}
```

- Mêmes routes, mêmes scopes et mêmes règles de visibilité que le flux agrégé. Un lecteur dont l'accès vient d'un trigger public seul reçoit la charge anonyme.
- Un flux par événement ne porte jamais de message `batch_event`, et un flux agrégé ne porte jamais ceux-ci.
- Le serveur plafonne chaque connexion par événement (`sse.event_stream_max_rate`, 100 événements par seconde par défaut). Au-delà, les événements sont écartés, pas mis en file, et un message `dropped` donne le nombre :

```text
event: dropped
data: {"type":"dropped","dropped":42}
```

- Une connexion qui reste au-dessus du plafond pendant 30 secondes est fermée : reconnectez-vous, ou baissez le débit de la source.
- `Last-Event-ID` n'est pas pris en charge. Le `id:` identifie seulement le message, le flux ne stocke rien et ce qui a été envoyé pendant une déconnexion n'est pas rejoué. Les événements envoyés à l'instant même de la connexion peuvent aussi être manqués : utilisez `GET /triggers/{id}/events` pour un historique complet.

## Gestion de la connexion

### Reconnexion automatique

`EventSource` se reconnecte tout seul. Vous pouvez personnaliser le comportement :

```javascript
eventSource.addEventListener('error', () => {
  if (eventSource.readyState === EventSource.CLOSED) {
    console.log('Connection closed, reconnecting...');
    // Recreate the connection after a delay
    setTimeout(() => {
      createEventSource();
    }, 5000);
  }
});
```

`fetchEventSource` réessaie aussi par défaut (`onerror` pour ajuster ou arrêter).

### Fermer proprement

```javascript
// Close the connection when it is no longer needed
eventSource.close();   // EventSource
controller.abort();    // fetchEventSource
```

## Utilisation avec React

```tsx
import { useEffect, useState } from 'react';
import { fetchEventSource } from '@microsoft/fetch-event-source';

function useEventStream(triggerId: string, accessToken: string) {
  const [received, setReceived] = useState(0);
  const [connected, setConnected] = useState(false);

  useEffect(() => {
    const controller = new AbortController();

    fetchEventSource(`/api/v1/events/stream/${triggerId}`, {
      headers: { Authorization: `Bearer ${accessToken}` },
      signal: controller.signal,
      onopen: async () => setConnected(true),
      onmessage(msg) {
        if (msg.event === 'event') {
          const data = JSON.parse(msg.data);
          setReceived((n) => n + (data.event_count ?? 1));
        }
      },
      onerror: () => setConnected(false),
    });

    return () => controller.abort();
  }, [triggerId, accessToken]);

  return { received, connected };
}
```

## Onglet émetteur (écho)

L'application web compte un événement qu'elle vient d'envoyer avant même de le recevoir par le stream. Pour ne pas le compter deux fois, elle ignore son propre écho, et seulement le sien.

- **Header** : `X-Ostrakon-Client-Id` sur `POST /triggers/:id/events` et `/events/batch`. Le web l'envoie sur ses requêtes authentifiées, avec un ID aléatoire par chargement de page (`[A-Za-z0-9_-]`, 8 à 64 caractères). L'ancien nom `X-Becounted-Client-Id` est encore lu en repli.
- **Valeur invalide** : un header absent ou hors du motif `^[A-Za-z0-9_-]{8,64}$` est ignoré, jamais rejeté (l'événement est accepté).
- **Stream** : pour un événement envoyé avec un JWT et un ID valide, le `source` du message `event` (de type `event` ou `batch_event`) porte `client_id`. Un onglet saute l'événement uniquement si `source.auth_type` vaut `jwt` et `source.client_id` est le sien. Un autre onglet, ou un autre appareil du même compte, le compte normalement.
- **Sans `client_id`** : un événement envoyé avec un JWT mais sans ID valide est compté par tous les onglets.
- **Clé d'API** : le header est ignoré, ces événements ne portent jamais de `client_id` et sont comptés partout.
- **Streams publics** : `client_id` n'est jamais exposé. Les lecteurs anonymes, et ceux dont l'accès vient de la seule visibilité publique du trigger, reçoivent un `source` public réduit à son type.

L'ID n'est pas stocké et ne sert pas de clé d'idempotence.

## Authentification avec SSE

Les streams privés s'authentifient par header, comme le reste de l'API :

- `Authorization: Bearer <access_token>` (JWT) ;
- `X-API-Key: <clé>` avec le scope `trigger:stats` (voir [API Keys](/docs/guides/api-keys)).

Pour une connexion qui se rouvre (réseau, redémarrage), repartez d'un access token à jour (15 minutes de validité, voir [Authentication](/docs/guides/authentication)).

## Bonnes pratiques

1. **Gérez les reconnexions** - Gérez les erreurs et rouvrez le stream avec un token à jour

2. **Fermez les connexions inutilisées** - Évitez les fuites de ressources

3. **Limitez le buffer** - Ne gardez pas trop d'événements en mémoire

4. **Utilisez le heartbeat** - Surveillez les heartbeats pour détecter les déconnexions

5. **Batch les mises à jour UI** - Évitez de re-render à chaque événement

## Exemple complet

```tsx
import { useEffect, useState } from 'react';
import { fetchEventSource } from '@microsoft/fetch-event-source';

function LiveCounter({ triggerId, accessToken }: { triggerId: string; accessToken: string }) {
  const [count, setCount] = useState(0);
  const [status, setStatus] = useState<'connecting' | 'connected' | 'error'>('connecting');

  useEffect(() => {
    const controller = new AbortController();

    fetchEventSource(`/api/v1/events/stream/${triggerId}`, {
      headers: { Authorization: `Bearer ${accessToken}` },
      signal: controller.signal,
      onopen: async () => setStatus('connected'),
      onerror: () => setStatus('error'),
      onmessage(msg) {
        // Named messages: connected, event, heartbeat
        if (msg.event === 'event') {
          const data = JSON.parse(msg.data);
          setCount((c) => c + (data.event_count ?? 1));
        }
      },
    });

    return () => controller.abort();
  }, [triggerId, accessToken]);

  return (
    <div>
      <div className={`status ${status}`}>{status}</div>
      <div className="count">{count}</div>
    </div>
  );
}
```

Le compteur part de zéro à la connexion : il compte les événements reçus, pas le total du trigger (`GET /triggers/{id}/stats`).
