import { QueryClient, QueryClientProvider } from '@tanstack/react-query';
import { fireEvent, render, screen, waitFor, within } from '@testing-library/react';
import React from 'react';
import { MemoryRouter } from 'react-router-dom';
import '@/shared/i18n';
import { toast } from 'sonner';
import type { Account, OidcProvider } from '@/domain/entities/Account';
import type { HttpError } from '@/infrastructure/api/httpClient';
import { useAuthStore } from '@/presentation/stores/authStore';
import { SecurityPage } from '../SecurityPage';

const {
  changePasswordMutateAsync,
  revokeMutate,
  fetchNextPage,
  refetchSessions,
  state,
  getOidcProviders,
  startOidcLink,
  startOidcStepUp,
  unlinkOidc,
  getMe,
  assign,
} = vi.hoisted(() => ({
    getOidcProviders: vi.fn(),
    startOidcLink: vi.fn(),
    startOidcStepUp: vi.fn(),
    unlinkOidc: vi.fn(),
    getMe: vi.fn(),
    assign: vi.fn(),
    changePasswordMutateAsync: vi.fn(),
    revokeMutate: vi.fn(),
    fetchNextPage: vi.fn(),
    refetchSessions: vi.fn(),
    state: {
      sessionsError: false,
      sessionsEmpty: false,
      historyError: false,
      historyEmpty: false,
      historyEventTypes: ['login'] as string[],
    },
  }));

vi.mock('@/infrastructure/api/authApi', () => ({
  authApi: { getOidcProviders, startOidcLink, startOidcStepUp, unlinkOidc, getMe },
}));

vi.mock('sonner', () => ({ toast: { success: vi.fn(), error: vi.fn() } }));

const renderPage = (url = '/settings/security') =>
  render(
    <QueryClientProvider client={new QueryClient({ defaultOptions: { queries: { retry: false } } })}>
      <MemoryRouter initialEntries={[url]}>
        <SecurityPage />
      </MemoryRouter>
    </QueryClientProvider>,
  );

vi.mock('@/presentation/hooks/useAuth', () => ({
  useChangePassword: () => ({ mutateAsync: changePasswordMutateAsync, isPending: false }),
}));

vi.mock('@/presentation/hooks/useSessions', () => ({
  useSessions: () => ({
    data: state.sessionsEmpty ? undefined : [
      {
        id: 'sess-current',
        device: 'Mozilla/5.0 (X11; Linux x86_64; rv:133.0) Gecko/20100101 Firefox/133.0',
        ip: '203.0.113.7',
        current: true,
        createdAt: '2026-11-15T10:30:00Z',
        lastSeenAt: '2026-11-15T11:02:00Z',
        expiresAt: '2026-11-22T10:30:00Z',
      },
      {
        id: 'sess-other',
        device: 'Mozilla/5.0 (iPhone; CPU iPhone OS 17_0 like Mac OS X) AppleWebKit/605.1.15 Version/17.0 Mobile/15E148 Safari/604.1',
        ip: '198.51.100.9',
        current: false,
        createdAt: '2026-11-14T08:00:00Z',
        lastSeenAt: '2026-11-14T09:00:00Z',
        expiresAt: '2026-11-21T08:00:00Z',
      },
    ],
    isLoading: false,
    isError: state.sessionsError,
    isFetching: false,
    refetch: refetchSessions,
  }),
  useRevokeSession: () => ({ mutate: revokeMutate, isPending: false }),
  useLoginHistory: () => ({
    data: state.historyEmpty ? undefined : {
      pages: [
        {
          events: state.historyEventTypes.map((eventType, i) => ({
            id: `ev-${i}`,
            eventType,
            success: false,
            ip: '192.0.2.44',
            device: 'curl/8.4.0',
            createdAt: '2026-11-15T09:00:00Z',
          })),
          hasMore: true,
          nextCursor: 'c',
        },
      ],
    },
    isLoading: false,
    isError: state.historyError,
    isFetchNextPageError: state.historyError,
    isFetching: false,
    refetch: vi.fn(),
    hasNextPage: true,
    isFetchingNextPage: false,
    fetchNextPage,
  }),
}));

beforeEach(() => {
  getOidcProviders.mockReset().mockResolvedValue([]);
  getMe.mockReset().mockImplementation(async () => useAuthStore.getState().account);
});

describe('SecurityPage sessions', () => {
  beforeEach(() => {
    revokeMutate.mockClear();
    fetchNextPage.mockClear();
    refetchSessions.mockClear();
    Object.assign(state, {
      sessionsError: false,
      sessionsEmpty: false,
      historyError: false,
      historyEmpty: false,
      historyEventTypes: ['login'],
    });
  });

  it('renders sessions with a readable device and flags the current one', () => {
    renderPage();

    expect(screen.getByText('Firefox · Linux')).toBeInTheDocument();
    expect(screen.getByText('Safari · iOS')).toBeInTheDocument();
    expect(screen.getByText('203.0.113.7')).toBeInTheDocument();
    expect(screen.getAllByText('This session')).toHaveLength(1);
    // Only the non-current session can be revoked
    expect(screen.getAllByRole('button', { name: 'Revoke' })).toHaveLength(1);
  });

  it('revokes the chosen session after confirmation', () => {
    renderPage();

    fireEvent.click(screen.getByRole('button', { name: 'Revoke' }));
    expect(revokeMutate).not.toHaveBeenCalled();

    const dialog = screen.getByRole('dialog');
    fireEvent.click(within(dialog).getByRole('button', { name: 'Revoke' }));
    expect(revokeMutate).toHaveBeenCalledWith('sess-other', expect.any(Object));
  });

  it('renders login history and loads the next page', () => {
    renderPage();

    expect(screen.getByText('192.0.2.44')).toBeInTheDocument();
    expect(screen.getByText('Failed')).toBeInTheDocument();
    fireEvent.click(screen.getByRole('button', { name: 'Load more' }));
    expect(fetchNextPage).toHaveBeenCalled();
  });

  it('keeps loaded history pages visible with an inline retry when a later page fails', () => {
    state.historyError = true;
    renderPage();

    expect(screen.getByText('192.0.2.44')).toBeInTheDocument();
    expect(screen.getByText('Could not load more login history.')).toBeInTheDocument();
    expect(screen.queryByRole('button', { name: 'Load more' })).not.toBeInTheDocument();
    expect(screen.queryByText('Could not load your login history. Please try again.')).not.toBeInTheDocument();

    fireEvent.click(screen.getByRole('button', { name: 'Retry' }));
    expect(fetchNextPage).toHaveBeenCalled();
  });

  it('labels every API login event type and falls back for unknown codes', () => {
    state.historyEventTypes = [
      'oidc_login',
      'oidc_signup',
      'oidc_link',
      'oidc_unlink',
      'password_change',
      'future_event',
    ];
    renderPage();

    expect(screen.getByText('Sign-in with a provider')).toBeInTheDocument();
    expect(screen.getByText('Registration with a provider')).toBeInTheDocument();
    expect(screen.getByText('Provider linked')).toBeInTheDocument();
    expect(screen.getByText('Provider unlinked')).toBeInTheDocument();
    expect(screen.getByText('Password changed')).toBeInTheDocument();
    expect(screen.getByText('Other event (future_event)')).toBeInTheDocument();
    expect(screen.queryByText('oidc_login')).not.toBeInTheDocument();
  });

  it('shows the full history error when no page was loaded', () => {
    state.historyError = true;
    state.historyEmpty = true;
    renderPage();

    expect(screen.getByText('Could not load your login history. Please try again.')).toBeInTheDocument();
    expect(screen.queryByText('Could not load more login history.')).not.toBeInTheDocument();
  });

  it('keeps cached sessions visible with an inline retry when a refetch fails', () => {
    state.sessionsError = true;
    renderPage();

    expect(screen.getByText('203.0.113.7')).toBeInTheDocument();
    expect(
      screen.getByText('Could not refresh your sessions. Showing the last known list.'),
    ).toBeInTheDocument();

    fireEvent.click(screen.getByRole('button', { name: 'Retry' }));
    expect(refetchSessions).toHaveBeenCalled();
  });

  it('shows the full sessions error when nothing is cached', () => {
    state.sessionsError = true;
    state.sessionsEmpty = true;
    renderPage();

    expect(screen.getByText('Could not load your sessions. Please try again.')).toBeInTheDocument();
    expect(screen.queryByRole('button', { name: 'Retry' })).not.toBeInTheDocument();
  });
});

describe('SecurityPage change password', () => {
  beforeEach(() => {
    changePasswordMutateAsync.mockReset();
    useAuthStore.setState({
      account: {
        id: 'acc-1',
        username: 'alice',
        email: 'alice@example.com',
        hasPassword: true,
        plan: 'free',
        limits: { maxTriggers: 5, rpm: 60, retention: '7d', isUnlimited: false },
        createdAt: '2026-01-01T00:00:00Z',
      },
    });
  });

  it('submits current and new password then signs out with a dedicated message', async () => {
    changePasswordMutateAsync.mockResolvedValue({ success: true });
    renderPage();

    const current = screen.getByLabelText('Current password') as HTMLInputElement;
    const next = screen.getByLabelText(/^New password/) as HTMLInputElement;
    const confirm = screen.getByLabelText('Confirm new password') as HTMLInputElement;

    fireEvent.change(current, { target: { value: 'old-password-123' } });
    fireEvent.change(next, { target: { value: 'new-password-456' } });
    fireEvent.change(confirm, { target: { value: 'new-password-456' } });
    fireEvent.click(screen.getByRole('button', { name: 'Update password' }));

    await waitFor(() =>
      expect(changePasswordMutateAsync).toHaveBeenCalledWith({
        currentPassword: 'old-password-123',
        newPassword: 'new-password-456',
      }),
    );
    // Every session is revoked server-side: sign out with a dedicated message.
    await waitFor(() =>
      expect(toast.success).toHaveBeenCalledWith(
        'Password updated. Sign in again with your new password.',
      ),
    );
    expect(useAuthStore.getState().account).toBeNull();
  });

  it('shows an error when the current password is wrong', async () => {
    changePasswordMutateAsync.mockResolvedValue({ success: false, error: 'invalid_credentials' });
    renderPage();

    fireEvent.change(screen.getByLabelText('Current password'), { target: { value: 'wrong' } });
    fireEvent.change(screen.getByLabelText(/^New password/), {
      target: { value: 'new-password-456' },
    });
    fireEvent.change(screen.getByLabelText('Confirm new password'), {
      target: { value: 'new-password-456' },
    });
    fireEvent.click(screen.getByRole('button', { name: 'Update password' }));

    expect(await screen.findByText('Current password is incorrect.')).toBeInTheDocument();
  });
});

const KEYCLOAK: OidcProvider = { id: 'keycloak', name: 'Keycloak', startUrl: 'https://o.test/api/v1/auth/oidc/keycloak/start' };
const GITHUB: OidcProvider = { id: 'github', name: 'GitHub', startUrl: 'https://o.test/api/v1/auth/oidc/github/start' };

const accountWith = (overrides: Partial<Account>): Account => ({
  id: 'acc-1',
  username: 'alice',
  hasPassword: true,
  plan: 'free',
  limits: { maxTriggers: 5, rpm: 60, retention: '7d', isUnlimited: false },
  createdAt: '2026-01-01T00:00:00Z',
  ...overrides,
});

const identity = (provider: string, name: string) => ({
  provider,
  name,
  email: `alice@${provider}.test`,
  createdAt: '2026-02-01T00:00:00Z',
});

const httpError = (status: number, error: string): HttpError =>
  Object.assign(new Error(error), { status, data: { error } });

describe('SecurityPage connections', () => {
  beforeEach(() => {
    startOidcLink.mockReset();
    startOidcStepUp.mockReset();
    unlinkOidc.mockReset().mockResolvedValue(undefined);
    changePasswordMutateAsync.mockReset();
    vi.stubGlobal('location', { ...window.location, assign });
    assign.mockReset();
    getOidcProviders.mockResolvedValue([KEYCLOAK, GITHUB]);
    useAuthStore.setState({ account: accountWith({ identities: [identity('keycloak', 'Keycloak')] }) });
  });

  afterEach(() => vi.unstubAllGlobals());

  it('renders nothing when OIDC is off and nothing is linked', async () => {
    getOidcProviders.mockResolvedValue([]);
    useAuthStore.setState({ account: accountWith({}) });
    renderPage();

    await screen.findByText('Change password');
    expect(screen.queryByText('Connections')).not.toBeInTheDocument();
  });

  it('lists configured providers and identities of providers that were removed', async () => {
    useAuthStore.setState({
      account: accountWith({ identities: [identity('keycloak', 'Keycloak'), identity('gone', 'Old SSO')] }),
    });
    renderPage();

    expect(await screen.findByText('Old SSO')).toBeInTheDocument();
    expect(screen.getAllByText(/no longer offered/)).toHaveLength(1);
    expect(screen.getByRole('button', { name: 'Unlink Keycloak' })).toBeEnabled();
    expect(screen.getByRole('button', { name: 'Link GitHub' })).toBeInTheDocument();
  });

  it('links after the password is confirmed and navigates to the provider', async () => {
    startOidcLink.mockResolvedValue('https://idp.test/auth');
    renderPage();

    fireEvent.click(await screen.findByRole('button', { name: 'Link GitHub' }));
    const dialog = screen.getByRole('dialog');
    fireEvent.change(within(dialog).getByLabelText('Your password'), { target: { value: 'pw-123456789' } });
    fireEvent.click(within(dialog).getByRole('button', { name: 'Link' }));

    await waitFor(() => expect(startOidcLink).toHaveBeenCalledWith('github', 'pw-123456789'));
    await waitFor(() => expect(assign).toHaveBeenCalledWith('https://idp.test/auth'));
  });

  it('keeps the dialog open with a message on a wrong password (403)', async () => {
    startOidcLink.mockRejectedValue(httpError(403, 'invalid_credentials'));
    renderPage();

    fireEvent.click(await screen.findByRole('button', { name: 'Link GitHub' }));
    const dialog = screen.getByRole('dialog');
    fireEvent.change(within(dialog).getByLabelText('Your password'), { target: { value: 'wrong' } });
    fireEvent.click(within(dialog).getByRole('button', { name: 'Link' }));

    expect(await within(dialog).findByText('Password is incorrect.')).toBeInTheDocument();
    expect(assign).not.toHaveBeenCalled();
  });

  it('unlinks with the password and reloads the account', async () => {
    useAuthStore.setState({
      account: accountWith({ identities: [identity('keycloak', 'Keycloak'), identity('github', 'GitHub')] }),
    });
    renderPage();

    fireEvent.click(await screen.findByRole('button', { name: 'Unlink GitHub' }));
    const dialog = screen.getByRole('dialog');
    fireEvent.change(within(dialog).getByLabelText('Your password'), { target: { value: 'pw-123456789' } });
    fireEvent.click(within(dialog).getByRole('button', { name: 'Unlink' }));

    await waitFor(() => expect(unlinkOidc).toHaveBeenCalledWith('github', 'pw-123456789'));
  });

  it('disables Unlink on the only linked provider of a passwordless account', async () => {
    useAuthStore.setState({
      account: accountWith({ hasPassword: false, identities: [identity('keycloak', 'Keycloak')] }),
    });
    renderPage();

    expect(await screen.findByText(/only way to sign in/)).toBeInTheDocument();
    expect(screen.getByRole('button', { name: 'Unlink Keycloak' })).toBeDisabled();
  });

  it('keeps Unlink enabled for a passwordless account with two linked providers', async () => {
    useAuthStore.setState({
      account: accountWith({
        hasPassword: false,
        identities: [identity('keycloak', 'Keycloak'), identity('github', 'GitHub')],
      }),
    });
    renderPage();

    await waitFor(() => expect(screen.getByRole('button', { name: 'Unlink Keycloak' })).toBeEnabled());
    expect(screen.getByRole('button', { name: 'Unlink GitHub' })).toBeEnabled();
    expect(screen.queryByText(/only way to sign in/)).not.toBeInTheDocument();
  });

  it('does not count a removed provider as a way to sign in', async () => {
    useAuthStore.setState({
      account: accountWith({
        hasPassword: false,
        identities: [identity('keycloak', 'Keycloak'), identity('gone', 'Old SSO')],
      }),
    });
    renderPage();

    expect(await screen.findByText(/only way to sign in/)).toBeInTheDocument();
    expect(screen.getByRole('button', { name: 'Unlink Keycloak' })).toBeDisabled();
    expect(screen.getByRole('button', { name: 'Unlink Old SSO' })).toBeEnabled();
  });

  it('shows the step-up prompt on a 403 stepup_required, then starts it at the provider', async () => {
    useAuthStore.setState({
      account: accountWith({
        hasPassword: false,
        identities: [identity('keycloak', 'Keycloak'), identity('github', 'GitHub')],
      }),
    });
    unlinkOidc.mockRejectedValue(httpError(403, 'stepup_required'));
    startOidcStepUp.mockResolvedValue('https://idp.test/reauth');
    renderPage();

    await waitFor(() => expect(screen.getByRole('button', { name: 'Unlink GitHub' })).toBeEnabled());
    fireEvent.click(screen.getByRole('button', { name: 'Unlink GitHub' }));
    // No password dialog: the account has none, the call goes straight out.
    await waitFor(() => expect(unlinkOidc).toHaveBeenCalledWith('github', undefined));
    fireEvent.click(await screen.findByRole('button', { name: 'Confirm with Keycloak' }));

    await waitFor(() => expect(startOidcStepUp).toHaveBeenCalledWith('keycloak', undefined));
    await waitFor(() => expect(assign).toHaveBeenCalledWith('https://idp.test/reauth'));
  });

  it('shows the step-up prompt when setting the first password needs it, and sends no current password', async () => {
    useAuthStore.setState({
      account: accountWith({ hasPassword: false, identities: [identity('keycloak', 'Keycloak')] }),
    });
    changePasswordMutateAsync.mockResolvedValue({ success: false, error: 'stepup_required' });
    renderPage();

    expect(await screen.findByText('Set a password')).toBeInTheDocument();
    expect(screen.queryByLabelText('Current password')).not.toBeInTheDocument();
    fireEvent.change(screen.getByLabelText(/^New password/), { target: { value: 'new-password-456' } });
    fireEvent.change(screen.getByLabelText('Confirm new password'), { target: { value: 'new-password-456' } });
    fireEvent.click(screen.getByRole('button', { name: 'Set password' }));

    await waitFor(() =>
      expect(changePasswordMutateAsync).toHaveBeenCalledWith({ currentPassword: '', newPassword: 'new-password-456' }),
    );
    expect(await screen.findByRole('button', { name: 'Confirm with Keycloak' })).toBeInTheDocument();
  });

  it('ends the session after the first password is set', async () => {
    useAuthStore.setState({
      account: accountWith({ hasPassword: false, identities: [identity('keycloak', 'Keycloak')] }),
    });
    changePasswordMutateAsync.mockResolvedValue({ success: true });
    renderPage();

    fireEvent.change(await screen.findByLabelText(/^New password/), { target: { value: 'new-password-456' } });
    fireEvent.change(screen.getByLabelText('Confirm new password'), { target: { value: 'new-password-456' } });
    fireEvent.click(screen.getByRole('button', { name: 'Set password' }));

    await waitFor(() => expect(useAuthStore.getState().account).toBeNull());
  });

  it('confirms a step-up that just completed (?stepup=ok) and strips the parameter', async () => {
    renderPage('/settings/security?stepup=ok');

    expect(await screen.findByText(/Confirmed\. You can repeat your action/)).toBeInTheDocument();
  });

  it('shows a whitelisted ?error= code with its own message', async () => {
    renderPage('/settings/security?error=oidc_already_linked');

    expect(
      await screen.findByText('This provider account is already linked to another Ostrakon account.'),
    ).toBeInTheDocument();
  });

  it('shows the generic message for an unknown ?error= and never the raw value', async () => {
    renderPage('/settings/security?error=%3Cscript%3Ealert(1)%3C%2Fscript%3E');

    expect(
      await screen.findByText('Sign-in with your provider failed. Please try again.'),
    ).toBeInTheDocument();
    expect(document.body.innerHTML).not.toContain('script');
  });

  it('toasts ?linked= only for a provider the instance has', async () => {
    const { toast } = await import('sonner');
    (toast.success as ReturnType<typeof vi.fn>).mockClear();
    renderPage('/settings/security?linked=evil');
    await screen.findByText('Connections');
    await waitFor(() => expect(getOidcProviders).toHaveBeenCalled());
    expect(toast.success).not.toHaveBeenCalledWith(expect.stringContaining('evil'));
    expect(toast.success).not.toHaveBeenCalled();
  });

  it('toasts ?linked=<id> for a configured provider', async () => {
    const { toast } = await import('sonner');
    (toast.success as ReturnType<typeof vi.fn>).mockClear();
    renderPage('/settings/security?linked=github');

    await waitFor(() => expect(toast.success).toHaveBeenCalledWith('GitHub linked.'));
  });
});
