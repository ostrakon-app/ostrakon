import { QueryClient, QueryClientProvider } from '@tanstack/react-query';
import { fireEvent, render, screen, waitFor } from '@testing-library/react';
import { MemoryRouter, Route, Routes, useLocation } from 'react-router-dom';
import '@/shared/i18n';
import type { HttpError } from '@/infrastructure/api/httpClient';
import { useAuthStore } from '@/presentation/stores/authStore';
import { DangerZonePage } from '../DangerZonePage';

const { deleteAccount, getOidcProviders, startOidcStepUp, assign } = vi.hoisted(() => ({
  deleteAccount: vi.fn(),
  getOidcProviders: vi.fn(),
  startOidcStepUp: vi.fn(),
  assign: vi.fn(),
}));

vi.mock('@/infrastructure/api/authApi', () => ({
  authApi: { deleteAccount, getOidcProviders, startOidcStepUp },
}));

const LoginProbe = () => {
  const { pathname, search } = useLocation();
  return <div>{`login page ${pathname}${search}`}</div>;
};

const SearchProbe = () => <div>{`query [${useLocation().search}]`}</div>;

const httpError = (status: number): HttpError => Object.assign(new Error('boom'), { status });

const renderPage = (entry = '/settings/danger') =>
  render(
    <QueryClientProvider client={new QueryClient()}>
      <MemoryRouter initialEntries={[entry]}>
      <Routes>
        <Route path="/settings/danger" element={<><DangerZonePage /><SearchProbe /></>} />
        <Route path="/auth/login" element={<LoginProbe />} />
      </Routes>
      </MemoryRouter>
    </QueryClientProvider>,
  );

const openDialog = (label = 'Your password') => {
  fireEvent.click(screen.getByRole('button', { name: 'Delete my account' }));
  return screen.getByLabelText(label);
};

const confirm = () => fireEvent.click(screen.getByRole('button', { name: 'Delete permanently' }));

beforeEach(() => {
  vi.clearAllMocks();
  useAuthStore.setState({
    accessToken: 'jwt',
    tokenExpiry: Date.now() + 60_000,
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

describe('DangerZonePage', () => {
  it('requires the password before enabling the confirm button', () => {
    renderPage();
    const field = openDialog();

    expect(screen.getByRole('button', { name: 'Delete permanently' })).toBeDisabled();
    expect(field).toHaveAttribute('type', 'password');

    fireEvent.change(field, { target: { value: 'my-password-123' } });
    expect(screen.getByRole('button', { name: 'Delete permanently' })).toBeEnabled();
  });

  it('logs out and redirects to the login with the deleted flag on 202', async () => {
    deleteAccount.mockResolvedValue({ success: true });
    renderPage();
    fireEvent.change(openDialog(), { target: { value: 'my-password-123' } });
    confirm();

    await screen.findByText('login page /auth/login?deleted=1');
    expect(deleteAccount).toHaveBeenCalledWith({ password: 'my-password-123' });
    expect(useAuthStore.getState().accessToken).toBeNull();
  });

  it('asks for confirm_username on passwordless accounts', async () => {
    useAuthStore.setState({
      account: {
        id: 'acc-1',
        username: 'alice',
        hasPassword: false,
        plan: 'free',
        limits: { maxTriggers: 5, rpm: 60, retention: '7d', isUnlimited: false },
        createdAt: '2026-01-01T00:00:00Z',
      },
    });
    deleteAccount.mockResolvedValue({ success: true });
    renderPage();
    const field = openDialog('Your username');
    expect(field).toHaveAttribute('type', 'text');

    fireEvent.change(field, { target: { value: ' alice ' } });
    confirm();

    await screen.findByText('login page /auth/login?deleted=1');
    expect(deleteAccount).toHaveBeenCalledWith({ confirmUsername: 'alice' });
  });

  it('shows an error in the field and keeps the session on a wrong password', async () => {
    deleteAccount.mockRejectedValue(httpError(403));
    renderPage();
    fireEvent.change(openDialog(), { target: { value: 'bad' } });
    confirm();

    expect(await screen.findByText('Invalid password.')).toBeInTheDocument();
    expect(useAuthStore.getState().accessToken).toBe('jwt');
    expect(screen.queryByText(/login page/)).not.toBeInTheDocument();
  });

  it('explains the shared organization conflict with a link to /orgs on 409', async () => {
    deleteAccount.mockRejectedValue(httpError(409));
    renderPage();
    fireEvent.change(openDialog(), { target: { value: 'my-password-123' } });
    confirm();

    const link = await screen.findByRole('link', { name: 'Go to organizations' });
    expect(link).toHaveAttribute('href', '/orgs');
    await waitFor(() => expect(useAuthStore.getState().accessToken).toBe('jwt'));
  });

  it('prompts a step-up on 403 stepup_required for a passwordless account, then starts it', async () => {
    useAuthStore.setState({
      account: {
        id: 'acc-1',
        username: 'alice',
        hasPassword: false,
        identities: [
          { provider: 'keycloak', name: 'Keycloak', email: 'alice@idp.test', createdAt: '2026-02-01T00:00:00Z' },
        ],
        plan: 'free',
        limits: { maxTriggers: 5, rpm: 60, retention: '7d', isUnlimited: false },
        createdAt: '2026-01-01T00:00:00Z',
      },
    });
    getOidcProviders.mockResolvedValue([{ id: 'keycloak', name: 'Keycloak', startUrl: 'https://x/start' }]);
    startOidcStepUp.mockResolvedValue('https://idp.test/reauth');
    vi.stubGlobal('location', { ...window.location, assign });
    deleteAccount.mockRejectedValue(
      Object.assign(new Error('stepup'), { status: 403, data: { error: 'stepup_required' } }),
    );
    renderPage();
    fireEvent.change(openDialog('Your username'), { target: { value: 'alice' } });
    confirm();

    fireEvent.click(await screen.findByRole('button', { name: 'Confirm with Keycloak' }));

    await waitFor(() => expect(startOidcStepUp).toHaveBeenCalledWith('keycloak', 'danger'));
    await waitFor(() => expect(assign).toHaveBeenCalledWith('https://idp.test/reauth'));
    expect(screen.queryByText('Username does not match.')).not.toBeInTheDocument();
    vi.unstubAllGlobals();
  });

  it('opens the delete confirmation ready after a step-up (?stepup=ok) and strips the query', async () => {
    useAuthStore.setState({
      account: {
        id: 'acc-1',
        username: 'alice',
        hasPassword: false,
        plan: 'free',
        limits: { maxTriggers: 5, rpm: 60, retention: '7d', isUnlimited: false },
        createdAt: '2026-01-01T00:00:00Z',
      },
    });
    deleteAccount.mockResolvedValue({ success: true });
    renderPage('/settings/danger?stepup=ok');

    expect(await screen.findByText(/Confirmed\. You can repeat your action/)).toBeInTheDocument();
    await screen.findByText('query []');
    fireEvent.change(screen.getByLabelText('Your username'), { target: { value: 'alice' } });
    confirm();

    await screen.findByText('login page /auth/login?deleted=1');
    expect(deleteAccount).toHaveBeenCalledWith({ confirmUsername: 'alice' });
  });

  it('shows the mapped message for a whitelisted ?error= and does not open the dialog', async () => {
    renderPage('/settings/danger?error=oidc_stepup_failed');

    expect(
      await screen.findByText('The confirmation failed. Sign in again at your provider, without reusing an older session.'),
    ).toBeInTheDocument();
    expect(screen.queryByLabelText('Your password')).not.toBeInTheDocument();
    expect(screen.queryByText(/Confirmed\. You can repeat/)).not.toBeInTheDocument();
  });

  it('shows the generic message for an unknown ?error= and never the raw value', async () => {
    renderPage('/settings/danger?error=%3Cscript%3Ealert(1)%3C%2Fscript%3E');

    expect(
      await screen.findByText('Sign-in with your provider failed. Please try again.'),
    ).toBeInTheDocument();
    expect(document.body.innerHTML).not.toContain('<script');
    expect(document.body.innerHTML).not.toContain('alert(1)');
  });
});
