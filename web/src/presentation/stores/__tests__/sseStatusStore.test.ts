import { SSEConnectionState } from '../../../domain/entities/SSEEvent';
import {
  computeEventsPerMinute,
  reduceConnectionState,
  useSSEStatusStore,
} from '../sseStatusStore';

const S = SSEConnectionState;

describe('computeEventsPerMinute', () => {
  it('counts only timestamps within the last 60 seconds', () => {
    const now = 1_000_000;
    const timestamps = [now - 10_000, now - 59_000, now - 61_000, now - 120_000];
    expect(computeEventsPerMinute(timestamps, now)).toBe(2);
  });

  it('returns 0 for an empty list', () => {
    expect(computeEventsPerMinute([], Date.now())).toBe(0);
  });
});

describe('reduceConnectionState', () => {
  it('is disconnected with no streams', () => {
    expect(reduceConnectionState([])).toBe(S.DISCONNECTED);
  });

  it('keeps connected when any stream is connected', () => {
    expect(reduceConnectionState([S.DISCONNECTED, S.CONNECTED, S.RECONNECTING])).toBe(S.CONNECTED);
  });

  it('falls back to connecting when no stream is connected', () => {
    expect(reduceConnectionState([S.DISCONNECTED, S.CONNECTING])).toBe(S.CONNECTING);
  });

  it('falls back to reconnecting over error', () => {
    expect(reduceConnectionState([S.ERROR, S.RECONNECTING])).toBe(S.RECONNECTING);
  });

  it('falls back to disconnected when all streams are idle', () => {
    expect(reduceConnectionState([S.DISCONNECTED, S.DISCONNECTED])).toBe(S.DISCONNECTED);
  });
});

describe('useSSEStatusStore', () => {
  beforeEach(() => {
    useSSEStatusStore.getState().reset();
  });

  it('starts with no streams and no events', () => {
    expect(useSSEStatusStore.getState().streams).toEqual({});
    expect(useSSEStatusStore.getState().eventTimestamps).toHaveLength(0);
  });

  it('tracks state per stream and drops streams on unregister', () => {
    useSSEStatusStore.getState().registerStream('a');
    useSSEStatusStore.getState().registerStream('b');
    useSSEStatusStore.getState().setStreamState('a', S.CONNECTED);
    useSSEStatusStore.getState().setStreamState('b', S.RECONNECTING);
    useSSEStatusStore.getState().unregisterStream('b');

    expect(useSSEStatusStore.getState().streams).toEqual({ a: S.CONNECTED });
  });

  it('records a batch count as multiple timestamps', () => {
    useSSEStatusStore.getState().recordEvent(3);
    expect(useSSEStatusStore.getState().eventTimestamps).toHaveLength(3);
  });

  it('caps the timestamp buffer', () => {
    useSSEStatusStore.getState().recordEvent(1300);
    expect(useSSEStatusStore.getState().eventTimestamps.length).toBeLessThanOrEqual(1200);
  });
});
