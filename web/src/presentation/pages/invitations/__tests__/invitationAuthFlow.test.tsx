import { QueryClient, QueryClientProvider } from '@tanstack/react-query';
import { fireEvent, render, screen } from '@testing-library/react';
import { MemoryRouter, Route, Routes } from 'react-router-dom';
import '@/shared/i18n';
import { PublicRoute } from '@/presentation/components/routing/PublicRoute';
import { AuthPage } from '@/presentation/pages/auth/AuthPage';
import { useAuthStore } from '@/presentation/stores/authStore';
import { AcceptInvitationPage } from '../AcceptInvitationPage';

const { previewInvitation, login } = vi.hoisted(() => ({
  previewInvitation: vi.fn(),
  login: vi.fn(),
}));

vi.mock('@/infrastructure/api/tenantApi', () => ({ tenantApi: { previewInvitation } }));
vi.mock('@/infrastructure/repositories', () => ({
  authRepository: {
    login,
    getMe: vi.fn().mockResolvedValue({ id: 'a1', plan: 'free', createdAt: '2026-01-01T00:00:00Z' }),
  },
}));

const DASHBOARD = 'dashboard page';

const preview = {
  tenantId: 'tenant-1',
  tenantName: 'Acme',
  tenantSlug: 'acme',
  role: 'member',
  expiresAt: '2026-02-01T00:00:00Z',
};

const renderAt = (url: string) =>
  render(
    <QueryClientProvider client={new QueryClient({ defaultOptions: { queries: { retry: false } } })}>
      <MemoryRouter initialEntries={[url]}>
        <Routes>
          <Route path="/invitations/:token" element={<AcceptInvitationPage />} />
          <Route
            path="/auth/login"
            element={
              <PublicRoute>
                <AuthPage mode="login" />
              </PublicRoute>
            }
          />
          <Route
            path="/auth/register"
            element={
              <PublicRoute>
                <AuthPage mode="register" />
              </PublicRoute>
            }
          />
          <Route
            path="/auth/generate"
            element={
              <PublicRoute>
                <AuthPage mode="register" />
              </PublicRoute>
            }
          />
          <Route path="/dashboard" element={<p>{DASHBOARD}</p>} />
        </Routes>
      </MemoryRouter>
    </QueryClientProvider>,
  );

const loggedOut = () =>
  useAuthStore.setState({
    accessToken: null,
    tokenExpiry: null,
    account: null,
    _hasHydrated: true,
    isRefreshing: false,
  });

const submitLogin = () => {
  fireEvent.change(document.getElementById('login-identifier')!, { target: { value: 'alice' } });
  fireEvent.change(document.getElementById('login-password')!, {
    target: { value: 'correct-horse-battery' },
  });
  fireEvent.submit(document.querySelector('form')!);
};

describe('invitation link while logged out', () => {
  beforeEach(() => {
    vi.clearAllMocks();
    previewInvitation.mockResolvedValue(preview);
    login.mockResolvedValue({ accessToken: 'jwt', refreshToken: '', expiresIn: 900 });
    loggedOut();
  });

  it('shows the log in / register card and does not call the preview', async () => {
    renderAt('/invitations/tok');
    expect(await screen.findByText('Log in to see this invitation')).toBeInTheDocument();
    expect(screen.getByRole('button', { name: 'Log in' })).toBeInTheDocument();
    expect(screen.getByRole('button', { name: 'Create an account' })).toBeInTheDocument();
    expect(previewInvitation).not.toHaveBeenCalled();
  });

  it('logs in and comes back to the invitation', async () => {
    renderAt('/invitations/tok');
    fireEvent.click(await screen.findByRole('button', { name: 'Log in' }));
    submitLogin();

    expect(await screen.findByText('Accept invitation')).toBeInTheDocument();
    expect(previewInvitation).toHaveBeenCalledWith('tok');
    expect(screen.queryByText('dashboard page')).not.toBeInTheDocument();
  });

  it('keeps the invitation through the register page, then logs in back to it', async () => {
    renderAt('/invitations/tok');
    fireEvent.click(await screen.findByRole('button', { name: 'Create an account' }));
    // /auth/generate opens the register tab; the sign-in tab is on the same page.
    fireEvent.click(screen.getByRole('button', { name: 'Sign In' }));
    submitLogin();

    expect(await screen.findByText('Accept invitation')).toBeInTheDocument();
  });

  it.each([
    'https://evil.example/invitations/tok',
    '//evil.example',
    '/dashboard-evil',
    '/invitations%2Ftok',
    'javascript:alert(1)',
  ])('falls back to the dashboard for the hostile redirect %j', async (redirect) => {
    renderAt(`/auth/login?redirect=${encodeURIComponent(redirect)}`);
    submitLogin();

    expect(await screen.findByText('dashboard page')).toBeInTheDocument();
    expect(previewInvitation).not.toHaveBeenCalled();
  });

  it('goes to the dashboard without a redirect', async () => {
    renderAt('/auth/login');
    submitLogin();
    expect(await screen.findByText('dashboard page')).toBeInTheDocument();
  });
});

describe('invitation link while logged in', () => {
  beforeEach(() => {
    vi.clearAllMocks();
    previewInvitation.mockResolvedValue(preview);
    useAuthStore.setState({
      accessToken: 'jwt',
      tokenExpiry: Date.now() + 600_000,
      _hasHydrated: true,
      isRefreshing: false,
    });
  });

  it('shows the preview straight away', async () => {
    renderAt('/invitations/tok');
    expect(await screen.findByText('Accept invitation')).toBeInTheDocument();
    expect(screen.queryByText('Log in to see this invitation')).not.toBeInTheDocument();
  });

  it('sends an already logged-in visitor of the login page to the invitation', async () => {
    renderAt('/auth/login?redirect=%2Finvitations%2Ftok');
    expect(await screen.findByText('Accept invitation')).toBeInTheDocument();
  });

  it('sends an already logged-in visitor of the login page to the dashboard on a hostile redirect', async () => {
    renderAt(`/auth/login?redirect=${encodeURIComponent('//evil.example')}`);
    expect(await screen.findByText(DASHBOARD)).toBeInTheDocument();
  });

  it('keeps the unavailable card for an expired invitation', async () => {
    previewInvitation.mockRejectedValue(new Error('invitation has expired'));
    renderAt('/invitations/tok');
    expect(await screen.findByText('This invitation has expired.')).toBeInTheDocument();
  });

  it('keeps the unavailable card for a generic failure', async () => {
    previewInvitation.mockRejectedValue(new Error('boom'));
    renderAt('/invitations/tok');
    expect(
      await screen.findByText('Failed to accept this invitation. Please try again.'),
    ).toBeInTheDocument();
  });
});
