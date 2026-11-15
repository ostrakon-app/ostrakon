import { create } from 'zustand';
import { SSEConnectionState } from '../../domain/entities/SSEEvent';

// Keeps the last minute's worth of event timestamps. Enough headroom for the
// default rpm limits without unbounded growth.
const MAX_EVENT_TIMESTAMPS = 1200;

interface SSEStatusState {
  /** Connection state per active stream, keyed by a unique stream id. */
  streams: Record<string, SSEConnectionState>;
  eventTimestamps: number[];
  registerStream: (id: string) => void;
  unregisterStream: (id: string) => void;
  setStreamState: (id: string, state: SSEConnectionState) => void;
  recordEvent: (count?: number) => void;
  reset: () => void;
}

/**
 * Global mirror of the active SSE connections, published by the useSSE hooks.
 * Lets the app shell show a live badge without opening its own connection
 * (a second all-events stream would double-count cache increments).
 *
 * Connection state is tracked per stream so one stream disconnecting does not
 * flip the badge offline while another is still live.
 */
export const useSSEStatusStore = create<SSEStatusState>()((set) => ({
  streams: {},
  eventTimestamps: [],

  registerStream: (id) =>
    set((state) => ({
      streams: { ...state.streams, [id]: SSEConnectionState.CONNECTING },
    })),

  unregisterStream: (id) =>
    set((state) => {
      const streams = { ...state.streams };
      delete streams[id];
      return { streams };
    }),

  setStreamState: (id, connectionState) =>
    set((state) => ({
      streams: { ...state.streams, [id]: connectionState },
    })),

  recordEvent: (count = 1) =>
    set((state) => {
      if (count < 1) return state;
      const timestamps = Array.from({ length: count }, () => Date.now());
      const eventTimestamps = [...state.eventTimestamps, ...timestamps];
      if (eventTimestamps.length > MAX_EVENT_TIMESTAMPS) {
        eventTimestamps.splice(0, eventTimestamps.length - MAX_EVENT_TIMESTAMPS);
      }
      return { eventTimestamps };
    }),

  reset: () => set({ streams: {}, eventTimestamps: [] }),
}));

/**
 * Aggregate state across streams: any live stream wins, otherwise the most
 * "active" non-idle state, otherwise disconnected.
 */
export function reduceConnectionState(states: SSEConnectionState[]): SSEConnectionState {
  if (states.includes(SSEConnectionState.CONNECTED)) return SSEConnectionState.CONNECTED;
  if (states.includes(SSEConnectionState.CONNECTING)) return SSEConnectionState.CONNECTING;
  if (states.includes(SSEConnectionState.RECONNECTING)) return SSEConnectionState.RECONNECTING;
  if (states.includes(SSEConnectionState.ERROR)) return SSEConnectionState.ERROR;
  return SSEConnectionState.DISCONNECTED;
}

/** Number of timestamps that fall within the last 60 seconds of `now`. */
export function computeEventsPerMinute(timestamps: number[], now: number): number {
  const cutoff = now - 60_000;
  let count = 0;
  for (const timestamp of timestamps) {
    if (timestamp >= cutoff) count += 1;
  }
  return count;
}
