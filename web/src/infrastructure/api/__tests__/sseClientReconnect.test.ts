import { SSEConnectionState } from '@/domain/entities/SSEEvent';
import { SSEClient } from '../sseClient';

const mocks = vi.hoisted(() => ({ fetchEventSource: vi.fn() }));

vi.mock('@microsoft/fetch-event-source', () => ({
  fetchEventSource: mocks.fetchEventSource,
  EventStreamContentType: 'text/event-stream',
}));

type Options = {
  onmessage: (e: { id?: string; event?: string; data: string }) => void;
  onerror: (err: unknown) => number | void;
  onclose: () => void;
};

const connectedMessage = { event: 'connected', data: JSON.stringify({ client_id: 'c1', subscriptions: [] }) };

const setup = (config: Partial<ConstructorParameters<typeof SSEClient>[0]> = {}) => {
  mocks.fetchEventSource.mockReset();
  mocks.fetchEventSource.mockResolvedValue(undefined);
  const onStateChange = vi.fn();
  const onReconnected = vi.fn();
  const client = new SSEClient({
    endpoint: 'public/stream/{id}',
    triggerId: 't1',
    onStateChange,
    onReconnected,
    initialRetryDelay: 1000,
    maxRetries: 2,
    ...config,
  });
  client.connect();
  const opts = mocks.fetchEventSource.mock.calls[0][1] as Options;
  // Mirror fetchEventSource: an error thrown by onclose is handed to onerror
  const serverClose = () => {
    try {
      opts.onclose();
    } catch (err) {
      return opts.onerror(err);
    }
    throw new Error('onclose did not throw: fetchEventSource would not retry');
  };
  return { client, opts, onStateChange, onReconnected, serverClose };
};

describe('SSEClient server-side close', () => {
  it('goes to RECONNECTING and returns a backoff delay', () => {
    const { opts, onStateChange, serverClose } = setup();
    opts.onmessage(connectedMessage);

    const delay = serverClose();

    expect(onStateChange).toHaveBeenLastCalledWith(SSEConnectionState.RECONNECTING);
    expect(delay).toBeGreaterThanOrEqual(1000);
    expect(delay).toBeLessThanOrEqual(1250);
  });

  it('resets the retry count after a successful reconnection', () => {
    const { opts, serverClose } = setup();
    opts.onmessage(connectedMessage);
    serverClose();
    opts.onmessage(connectedMessage);

    const delay = serverClose() as number;

    expect(delay).toBeLessThanOrEqual(1250);
  });

  it('gives up with ERROR once the shared maxRetries is exhausted', () => {
    const { onStateChange, serverClose } = setup();

    serverClose();
    serverClose();

    expect(() => serverClose()).toThrow();
    expect(onStateChange).toHaveBeenLastCalledWith(SSEConnectionState.ERROR);
  });

  it('notifies onReconnected once after a close followed by a connection', () => {
    const { opts, onReconnected, serverClose } = setup();
    opts.onmessage(connectedMessage);
    expect(onReconnected).not.toHaveBeenCalled();

    serverClose();
    opts.onmessage(connectedMessage);
    opts.onmessage(connectedMessage);

    expect(onReconnected).toHaveBeenCalledTimes(1);
  });

  it('does not notify onReconnected on the initial connection or a plain error retry', () => {
    const { opts, onReconnected } = setup();
    opts.onmessage(connectedMessage);
    opts.onerror(new Error('network'));
    opts.onmessage(connectedMessage);

    expect(onReconnected).not.toHaveBeenCalled();
  });
});

describe('SSEClient manual close', () => {
  it('does not reconnect when closed after disconnect()', () => {
    const { client, opts, onReconnected } = setup();
    opts.onmessage(connectedMessage);

    client.disconnect();

    expect(() => opts.onclose()).not.toThrow();
    expect(client.getState()).toBe(SSEConnectionState.DISCONNECTED);
    expect(onReconnected).not.toHaveBeenCalled();
  });
});
