import { render, screen, waitFor } from '@testing-library/react';
import React from 'react';
import type { Account } from '@/domain/entities/Account';
import { useAuthStore } from '@/presentation/stores/authStore';
import { PublicShell } from '../PublicShell';

vi.mock('../AppShell', () => ({
  AppShell: ({ children }: { children: React.ReactNode }) => (
    <div data-testid="app-shell">{children}</div>
  ),
}));

vi.mock('../MarketingShell', () => ({
  MarketingShell: ({ children }: { children: React.ReactNode }) => (
    <div data-testid="marketing-shell">{children}</div>
  ),
}));

const account: Account = {
  id: 'acct-1234-5678',
  plan: 'pro',
  limits: { maxTriggers: 10, rpm: 60, retention: '30d', isUnlimited: false },
  createdAt: '2026-01-01T00:00:00Z',
};

const expiredSession = () =>
  useAuthStore.setState({
    accessToken: 'expired-token',
    tokenExpiry: Date.now() - 1_000,
    account,
    _hasHydrated: true,
    isRefreshing: false,
  });

beforeEach(() => {
  localStorage.clear();
  useAuthStore.setState({
    accessToken: null,
    tokenExpiry: null,
    account: null,
    _hasHydrated: false,
    isRefreshing: false,
  });
});

afterEach(() => {
  vi.unstubAllGlobals();
});

describe('PublicShell', () => {
  it('renders the marketing shell for a guest without a refresh attempt', () => {
    const fetchMock = vi.fn();
    vi.stubGlobal('fetch', fetchMock);

    render(<PublicShell>{null}</PublicShell>);

    expect(screen.getByTestId('marketing-shell')).toBeInTheDocument();
    expect(screen.queryByTestId('app-shell')).not.toBeInTheDocument();
    expect(fetchMock).not.toHaveBeenCalled();
  });

  it('stays in the app shell while a successful refresh restores the session', async () => {
    expiredSession();
    const fetchMock = vi.fn().mockResolvedValue({
      ok: true,
      json: async () => ({ access_token: 'fresh-token', expires_in: 900 }),
    });
    vi.stubGlobal('fetch', fetchMock);

    render(<PublicShell>{null}</PublicShell>);

    // No flash to the guest shell during the refresh attempt.
    expect(screen.getByTestId('app-shell')).toBeInTheDocument();
    expect(screen.queryByTestId('marketing-shell')).not.toBeInTheDocument();

    await waitFor(() => expect(useAuthStore.getState().accessToken).toBe('fresh-token'));
    expect(screen.getByTestId('app-shell')).toBeInTheDocument();
    expect(screen.queryByTestId('marketing-shell')).not.toBeInTheDocument();
  });

  it('falls back to the marketing shell when the refresh fails', async () => {
    expiredSession();
    const fetchMock = vi.fn().mockResolvedValue({ ok: false, json: async () => ({}) });
    vi.stubGlobal('fetch', fetchMock);

    render(<PublicShell>{null}</PublicShell>);

    await waitFor(() => expect(screen.getByTestId('marketing-shell')).toBeInTheDocument());
    expect(screen.queryByTestId('app-shell')).not.toBeInTheDocument();
    expect(fetchMock).toHaveBeenCalledTimes(1);
  });

  it('coalesces concurrent refresh attempts into a single request', async () => {
    expiredSession();
    let resolveFetch!: (value: Response) => void;
    const fetchPromise = new Promise<Response>((resolve) => {
      resolveFetch = resolve;
    });
    const fetchMock = vi.fn(() => fetchPromise);
    vi.stubGlobal('fetch', fetchMock);

    render(
      <>
        <PublicShell>{null}</PublicShell>
        <PublicShell>{null}</PublicShell>
      </>,
    );

    await waitFor(() => expect(fetchMock).toHaveBeenCalledTimes(1));

    resolveFetch({
      ok: true,
      json: async () => ({ access_token: 'fresh-token', expires_in: 900 }),
    } as Response);

    await waitFor(() => expect(useAuthStore.getState().accessToken).toBe('fresh-token'));
    expect(fetchMock).toHaveBeenCalledTimes(1);
  });
});
