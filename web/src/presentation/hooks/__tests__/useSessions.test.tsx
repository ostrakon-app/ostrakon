import { QueryClient, QueryClientProvider } from '@tanstack/react-query';
import { act, renderHook, waitFor } from '@testing-library/react';
import React from 'react';
import { sessionApi } from '@/infrastructure/api/sessionApi';
import { LOGIN_HISTORY_QUERY_KEY, SESSIONS_QUERY_KEY, useRevokeSession } from '../useSessions';

vi.mock('@/infrastructure/api/sessionApi', () => ({
  sessionApi: { list: vi.fn(), revoke: vi.fn(), loginHistory: vi.fn() },
}));

describe('useRevokeSession', () => {
  beforeEach(() => vi.clearAllMocks());

  it('invalidates both the sessions and the login history queries after a revoke', async () => {
    vi.mocked(sessionApi.revoke).mockResolvedValue(undefined);
    const queryClient = new QueryClient({ defaultOptions: { queries: { retry: false } } });
    const invalidate = vi.spyOn(queryClient, 'invalidateQueries');
    const wrapper = ({ children }: { children: React.ReactNode }) => (
      <QueryClientProvider client={queryClient}>{children}</QueryClientProvider>
    );

    const { result } = renderHook(() => useRevokeSession(), { wrapper });
    await act(async () => {
      await result.current.mutateAsync('s1');
    });

    await waitFor(() => expect(invalidate).toHaveBeenCalledTimes(2));
    expect(sessionApi.revoke).toHaveBeenCalledWith('s1');
    expect(invalidate).toHaveBeenCalledWith({ queryKey: SESSIONS_QUERY_KEY });
    expect(invalidate).toHaveBeenCalledWith({ queryKey: LOGIN_HISTORY_QUERY_KEY });
  });

  it('does not invalidate anything when the revoke fails', async () => {
    vi.mocked(sessionApi.revoke).mockRejectedValue(new Error('boom'));
    const queryClient = new QueryClient({ defaultOptions: { queries: { retry: false } } });
    const invalidate = vi.spyOn(queryClient, 'invalidateQueries');
    const wrapper = ({ children }: { children: React.ReactNode }) => (
      <QueryClientProvider client={queryClient}>{children}</QueryClientProvider>
    );

    const { result } = renderHook(() => useRevokeSession(), { wrapper });
    await act(async () => {
      await result.current.mutateAsync('s1').catch(() => undefined);
    });

    expect(invalidate).not.toHaveBeenCalled();
  });
});
