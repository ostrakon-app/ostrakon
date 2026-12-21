import { focusManager, QueryClient, QueryClientProvider } from '@tanstack/react-query';
import { act, renderHook, waitFor } from '@testing-library/react';
import React from 'react';
import type { SystemFeatures } from '@/domain/entities/SystemFeatures';
import { systemApi } from '@/infrastructure/api/systemApi';
import { useAuthStore } from '../../stores/authStore';
import { useFeatures } from '../useFeatures';
import { usePublicTriggersEnabled } from '../usePublicTriggersEnabled';

vi.mock('@/infrastructure/api/systemApi', () => ({ systemApi: { info: vi.fn(), features: vi.fn() } }));

const features = (overrides: Partial<SystemFeatures> = {}): SystemFeatures => ({
  edition: 'community',
  publicTriggers: true,
  signup: true,
  ...overrides,
});

const setup = () => {
  const queryClient = new QueryClient();
  const wrapper = ({ children }: { children: React.ReactNode }) => (
    <QueryClientProvider client={queryClient}>{children}</QueryClientProvider>
  );
  return { queryClient, wrapper };
};

describe('useFeatures', () => {
  beforeEach(() => {
    vi.clearAllMocks();
    vi.mocked(systemApi.features).mockResolvedValue(features());
    useAuthStore.setState({ accessToken: null });
  });

  afterEach(() => {
    focusManager.setFocused(undefined);
  });

  it('fetches without a session', async () => {
    const { wrapper } = setup();

    const { result } = renderHook(() => useFeatures(), { wrapper });

    await waitFor(() => expect(result.current.data).toEqual(features()));
    expect(systemApi.features).toHaveBeenCalledTimes(1);
  });

  it('asks once per page load: no refetch on focus, remount or reconnect', async () => {
    const { wrapper } = setup();
    const first = renderHook(() => useFeatures(), { wrapper });
    await waitFor(() => expect(first.result.current.data).toBeDefined());

    act(() => {
      focusManager.setFocused(false);
      focusManager.setFocused(true);
    });
    first.unmount();
    const second = renderHook(() => useFeatures(), { wrapper });
    await new Promise((resolve) => setTimeout(resolve, 20));

    expect(second.result.current.data).toEqual(features());
    expect(systemApi.features).toHaveBeenCalledTimes(1);
  });

  it('does not retry a failure (older API)', async () => {
    vi.mocked(systemApi.features).mockRejectedValue(new Error('Not Found'));
    const { wrapper } = setup();

    const { result } = renderHook(() => useFeatures(), { wrapper });

    await waitFor(() => expect(result.current.isError).toBe(true));
    expect(systemApi.features).toHaveBeenCalledTimes(1);
  });

  it('does not refetch an errored query when new observers mount', async () => {
    vi.mocked(systemApi.features).mockRejectedValue(new Error('Too Many Requests'));
    const { wrapper } = setup();
    const first = renderHook(() => useFeatures(), { wrapper });
    await waitFor(() => expect(first.result.current.isError).toBe(true));

    renderHook(() => useFeatures(), { wrapper });
    renderHook(() => useFeatures(), { wrapper }).unmount();
    const late = renderHook(() => useFeatures(), { wrapper });
    await new Promise((resolve) => setTimeout(resolve, 20));

    expect(late.result.current.isError).toBe(true);
    expect(systemApi.features).toHaveBeenCalledTimes(1);
  });
});

describe('usePublicTriggersEnabled', () => {
  beforeEach(() => {
    vi.clearAllMocks();
  });

  it('is enabled and not ready while loading', () => {
    vi.mocked(systemApi.features).mockReturnValue(new Promise(() => {}));
    const { wrapper } = setup();

    const { result } = renderHook(() => usePublicTriggersEnabled(), { wrapper });

    expect(result.current).toEqual({ publicTriggersEnabled: true, ready: false });
  });

  it('is disabled when the instance says so', async () => {
    vi.mocked(systemApi.features).mockResolvedValue(features({ publicTriggers: false }));
    const { wrapper } = setup();

    const { result } = renderHook(() => usePublicTriggersEnabled(), { wrapper });

    await waitFor(() => expect(result.current).toEqual({ publicTriggersEnabled: false, ready: true }));
  });

  it('falls back to enabled when the endpoint is missing', async () => {
    vi.mocked(systemApi.features).mockRejectedValue(new Error('Not Found'));
    const { wrapper } = setup();

    const { result } = renderHook(() => usePublicTriggersEnabled(), { wrapper });

    await waitFor(() => expect(result.current.ready).toBe(true));
    expect(result.current.publicTriggersEnabled).toBe(true);
  });
});
