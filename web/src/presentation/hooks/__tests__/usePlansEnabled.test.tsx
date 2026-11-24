import { QueryClient, QueryClientProvider } from '@tanstack/react-query';
import { renderHook, waitFor } from '@testing-library/react';
import React from 'react';
import type { SystemInfo } from '@/domain/entities/SystemInfo';
import { systemApi } from '@/infrastructure/api/systemApi';
import { useAuthStore } from '../../stores/authStore';
import { usePlansEnabled } from '../usePlansEnabled';

vi.mock('@/infrastructure/api/systemApi', () => ({ systemApi: { info: vi.fn() } }));

const info = (overrides: Partial<SystemInfo>): SystemInfo => ({
  version: 'v0.6.1',
  commit: 'aaaaaaa1111111',
  buildDate: '2026-11-18T10:00:00Z',
  environment: 'prod',
  edition: 'saas',
  plansEnabled: true,
  migration: { applied: 13, expected: 13, dirty: false },
  timescaledbVersion: '2.24.0',
  ...overrides,
});

const wrapper = ({ children }: { children: React.ReactNode }) => (
  <QueryClientProvider client={new QueryClient()}>{children}</QueryClientProvider>
);

describe('usePlansEnabled', () => {
  beforeEach(() => {
    vi.clearAllMocks();
    useAuthStore.setState({ accessToken: 'access-123' });
  });

  afterEach(() => {
    useAuthStore.setState({ accessToken: null });
  });

  it('is off and not ready while the system info loads', () => {
    vi.mocked(systemApi.info).mockReturnValue(new Promise(() => {}));

    const { result } = renderHook(() => usePlansEnabled(), { wrapper });

    expect(result.current).toEqual({ plansEnabled: false, ready: false });
  });

  it('is on for a SaaS instance once loaded', async () => {
    vi.mocked(systemApi.info).mockResolvedValue(info({ edition: 'saas', plansEnabled: true }));

    const { result } = renderHook(() => usePlansEnabled(), { wrapper });

    await waitFor(() => expect(result.current).toEqual({ plansEnabled: true, ready: true }));
  });

  it('stays off for a community instance', async () => {
    vi.mocked(systemApi.info).mockResolvedValue(info({ edition: 'community', plansEnabled: false }));

    const { result } = renderHook(() => usePlansEnabled(), { wrapper });

    await waitFor(() => expect(result.current.ready).toBe(true));
    expect(result.current.plansEnabled).toBe(false);
  });

  it('stays off, and ready, when the system info fails', async () => {
    vi.mocked(systemApi.info).mockRejectedValue(new Error('boom'));

    const { result } = renderHook(() => usePlansEnabled(), { wrapper });

    await waitFor(() => expect(result.current.ready).toBe(true));
    expect(result.current.plansEnabled).toBe(false);
  });

  it('follows plansEnabled, not the edition name', async () => {
    vi.mocked(systemApi.info).mockResolvedValue(info({ edition: 'community', plansEnabled: true }));

    const { result } = renderHook(() => usePlansEnabled(), { wrapper });

    await waitFor(() => expect(result.current.plansEnabled).toBe(true));
  });
});
