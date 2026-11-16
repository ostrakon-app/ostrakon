import { QueryClient, QueryClientProvider } from '@tanstack/react-query';
import { renderHook } from '@testing-library/react';
import React from 'react';
import { toast } from 'sonner';
import { useSSEPublicTriggerEvents } from '../useSSE';

const mocks = vi.hoisted(() => ({ publicTriggerEvents: vi.fn() }));

vi.mock('@/infrastructure/api/sseClient', async (importOriginal) => {
  const actual = await importOriginal<typeof import('@/infrastructure/api/sseClient')>();
  return {
    ...actual,
    createSSEClient: { ...actual.createSSEClient, publicTriggerEvents: mocks.publicTriggerEvents },
  };
});

vi.mock('sonner', () => ({ toast: { success: vi.fn() } }));

vi.mock('react-i18next', () => ({
  useTranslation: () => ({ t: (key: string) => key }),
}));

const wrapper = ({ children }: { children: React.ReactNode }) => (
  <QueryClientProvider client={new QueryClient()}>{children}</QueryClientProvider>
);

describe('useSSE reconnect toast', () => {
  beforeEach(() => {
    vi.clearAllMocks();
    mocks.publicTriggerEvents.mockReturnValue({ connect: vi.fn(), disconnect: vi.fn(), reconnect: vi.fn() });
  });

  it('toasts once when the client reports a reconnection', () => {
    renderHook(() => useSSEPublicTriggerEvents('trigger-1'), { wrapper });
    const config = mocks.publicTriggerEvents.mock.calls.at(-1)?.[1];

    expect(toast.success).not.toHaveBeenCalled();
    config.onReconnected();

    expect(toast.success).toHaveBeenCalledTimes(1);
    expect(toast.success).toHaveBeenCalledWith('sse.reconnected', { id: 'sse-reconnected' });
  });
});
