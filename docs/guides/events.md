# Real-time Events

BeCounted supporte le streaming d'événements en temps réel via Server-Sent Events (SSE).

## Qu'est-ce que SSE ?

**Server-Sent Events** est une technologie qui permet au serveur d'envoyer des mises à jour au client via une connexion HTTP persistante. C'est plus simple que WebSockets et parfait pour les flux unidirectionnels.

## Se connecter au stream

### Tous les événements

```javascript
const token = 'VOTRE_TOKEN';

// Le token est passé en query parameter car EventSource
// ne supporte pas les headers personnalisés dans le navigateur
const eventSource = new EventSource(
  `https://api.becounted.io/api/v1/events/stream?token=${token}`
);

eventSource.onmessage = (event) => {
  const data = JSON.parse(event.data);
  console.log('Nouvel événement:', data);
};

eventSource.onerror = (error) => {
  console.error('Erreur SSE:', error);
};
```

### Événements d'un trigger spécifique

```javascript
const token = 'VOTRE_TOKEN';

const eventSource = new EventSource(
  `https://api.becounted.io/api/v1/events/stream/${triggerId}?token=${token}`
);
```

### Stream public (sans auth)

```javascript
const eventSource = new EventSource(
  `https://api.becounted.io/api/v1/public/events/stream/${publicTriggerId}`
);
```

## Types d'événements

Le stream envoie différents types d'événements :

### event

Nouvel événement créé :

```json
{
  "type": "event",
  "data": {
    "id": "evt_abc123",
    "triggerId": "trg_xyz",
    "metadata": {"page": "/home"},
    "createdAt": "2024-01-15T10:30:00Z"
  }
}
```

### heartbeat

Signal de maintien de connexion (toutes les 30 secondes) :

```json
{
  "type": "heartbeat",
  "data": {
    "timestamp": "2024-01-15T10:30:30Z"
  }
}
```

### stats

Mise à jour des statistiques :

```json
{
  "type": "stats",
  "data": {
    "triggerId": "trg_xyz",
    "total": 15421,
    "today": 343
  }
}
```

## Gestion de la connexion

### Reconnexion automatique

EventSource gère automatiquement les reconnexions. Vous pouvez personnaliser le comportement :

```javascript
eventSource.onerror = (error) => {
  if (eventSource.readyState === EventSource.CLOSED) {
    console.log('Connexion fermée, reconnexion...');
    // Recréer la connexion après un délai
    setTimeout(() => {
      createEventSource();
    }, 5000);
  }
};
```

### Fermer proprement

```javascript
// Fermer la connexion quand elle n'est plus nécessaire
eventSource.close();
```

## Utilisation avec React

```tsx
import { useEffect, useState } from 'react';

interface Event {
  id: string;
  triggerId: string;
  metadata: Record<string, unknown>;
  createdAt: string;
}

function useEventStream(triggerId: string, token: string) {
  const [events, setEvents] = useState<Event[]>([]);
  const [connected, setConnected] = useState(false);

  useEffect(() => {
    const eventSource = new EventSource(
      `/api/v1/events/stream/${triggerId}?token=${token}`
    );

    eventSource.onopen = () => {
      setConnected(true);
    };

    eventSource.onmessage = (e) => {
      const data = JSON.parse(e.data);
      if (data.type === 'event') {
        setEvents(prev => [data.data, ...prev].slice(0, 100));
      }
    };

    eventSource.onerror = () => {
      setConnected(false);
    };

    return () => {
      eventSource.close();
    };
  }, [triggerId, token]);

  return { events, connected };
}
```

## Onglet émetteur (écho)

L'application web compte un événement qu'elle vient d'envoyer avant même de le recevoir par le stream. Pour ne pas le compter deux fois, elle ignore son propre écho, et seulement le sien.

- **Header** : `X-Becounted-Client-Id` sur `POST /triggers/:id/events` et `/events/batch`. Le web l'envoie sur ses requêtes authentifiées, avec un ID aléatoire par chargement de page (`[A-Za-z0-9_-]`, 8 à 64 caractères).
- **Valeur invalide** : un header absent ou hors du motif `^[A-Za-z0-9_-]{8,64}$` est ignoré, jamais rejeté (l'événement est accepté).
- **Stream** : pour un événement envoyé avec un JWT et un ID valide, le `source` du message `event` / `batch_event` porte `client_id`. Un onglet saute l'événement uniquement si `source.auth_type` vaut `jwt` et `source.client_id` est le sien. Un autre onglet, ou un autre appareil du même compte, le compte normalement.
- **Sans `client_id`** : un événement envoyé avec un JWT mais sans ID valide est compté par tous les onglets.
- **Clé d'API** : le header est ignoré, ces événements ne portent jamais de `client_id` et sont comptés partout.
- **Streams publics** : `client_id` n'est jamais exposé. Les lecteurs anonymes, et ceux dont l'accès vient de la seule visibilité publique du trigger, reçoivent un `source` public réduit à son type.

L'ID n'est pas stocké et ne sert pas de clé d'idempotence.

## Authentification avec SSE

EventSource ne supporte pas les headers personnalisés nativement. Utilisez un query parameter :

```javascript
// Le token est passé en query parameter
const eventSource = new EventSource(
  `/api/v1/events/stream?token=${accessToken}`
);
```

## Bonnes pratiques

1. **Gérez les reconnexions** - SSE se reconnecte automatiquement, mais gérez les erreurs

2. **Fermez les connexions inutilisées** - Évitez les fuites de ressources

3. **Limitez le buffer** - Ne gardez pas trop d'événements en mémoire

4. **Utilisez le heartbeat** - Surveillez les heartbeats pour détecter les déconnexions

5. **Batch les mises à jour UI** - Évitez de re-render à chaque événement

## Exemple complet

```tsx
function LiveCounter({ triggerId }: { triggerId: string }) {
  const [count, setCount] = useState(0);
  const [status, setStatus] = useState<'connecting' | 'connected' | 'error'>('connecting');

  useEffect(() => {
    const token = localStorage.getItem('accessToken');
    const es = new EventSource(`/api/v1/events/stream/${triggerId}?token=${token}`);

    es.onopen = () => setStatus('connected');
    es.onerror = () => setStatus('error');

    es.onmessage = (e) => {
      const data = JSON.parse(e.data);
      if (data.type === 'event') {
        setCount(c => c + 1);
      }
      if (data.type === 'stats') {
        setCount(data.data.total);
      }
    };

    return () => es.close();
  }, [triggerId]);

  return (
    <div>
      <div className={`status ${status}`}>{status}</div>
      <div className="count">{count}</div>
    </div>
  );
}
```
