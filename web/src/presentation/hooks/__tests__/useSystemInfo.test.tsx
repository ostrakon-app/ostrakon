import { focusManager, QueryClient, QueryClientProvider } from '@tanstack/react-query';
import { act, renderHook, waitFor } from '@testing-library/react';
import React from 'react';
import type { SystemInfo } from '@/domain/entities/SystemInfo';
import { systemApi } from '@/infrastructure/api/systemApi';
import { useAuthStore } from '../../stores/authStore';
import { SYSTEM_INFO_QUERY_KEY, SYSTEM_INFO_STALE_MS, useSystemInfo } from '../useSystemInfo';

vi.mock('@/infrastructure/api/systemApi', () => ({ systemApi: { info: vi.fn() } }));

const info: SystemInfo = {
  version: 'v0.6.1',
  commit: 'aaaaaaa1111111',
  buildDate: '2026-11-18T10:00:00Z',
  environment: 'prod',
  edition: 'saas',
  plansEnabled: true,
  migration: { applied: 13, expected: 13, dirty: false },
  timescaledbVersion: '2.24.0',
};

const setup = () => {
  const queryClient = new QueryClient();
  const wrapper = ({ children }: { children: React.ReactNode }) => (
    <QueryClientProvider client={queryClient}>{children}</QueryClientProvider>
  );
  return { queryClient, wrapper };
};

const refocus = () =>
  act(() => {
    focusManager.setFocused(false);
    focusManager.setFocused(true);
  });

describe('useSystemInfo', () => {
  beforeEach(() => {
    vi.clearAllMocks();
    vi.mocked(systemApi.info).mockResolvedValue(info);
    useAuthStore.setState({ accessToken: 'access-123' });
  });

  afterEach(() => {
    focusManager.setFocused(undefined);
    useAuthStore.setState({ accessToken: null });
  });

  it('does not fetch without an access token', async () => {
    useAuthStore.setState({ accessToken: null });
    const { wrapper } = setup();

    renderHook(() => useSystemInfo(), { wrapper });
    await new Promise((resolve) => setTimeout(resolve, 20));

    expect(systemApi.info).not.toHaveBeenCalled();
  });

  it('refetches when the tab regains focus once the data is stale', async () => {
    const { queryClient, wrapper } = setup();
    const { result } = renderHook(() => useSystemInfo(), { wrapper });
    await waitFor(() => expect(result.current.data).toEqual(info));
    expect(systemApi.info).toHaveBeenCalledTimes(1);

    queryClient.setQueryData(SYSTEM_INFO_QUERY_KEY, info, {
      updatedAt: Date.now() - SYSTEM_INFO_STALE_MS - 1_000,
    });
    refocus();

    await waitFor(() => expect(systemApi.info).toHaveBeenCalledTimes(2));
  });

  it('does not refetch on focus while the data is fresh', async () => {
    const { wrapper } = setup();
    const { result } = renderHook(() => useSystemInfo(), { wrapper });
    await waitFor(() => expect(result.current.data).toEqual(info));

    refocus();
    await new Promise((resolve) => setTimeout(resolve, 20));

    expect(systemApi.info).toHaveBeenCalledTimes(1);
  });

  it('stays silent on failure', async () => {
    vi.mocked(systemApi.info).mockRejectedValue(new Error('boom'));
    const { wrapper } = setup();

    const { result } = renderHook(() => useSystemInfo(), { wrapper });

    await waitFor(() => expect(result.current.isError).toBe(true));
    expect(systemApi.info).toHaveBeenCalledTimes(1);
  });
});
