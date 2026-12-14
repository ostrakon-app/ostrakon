import { render, screen } from '@testing-library/react';
import { MemoryRouter, Route, Routes, useLocation } from 'react-router-dom';
import '@/shared/i18n';
import { useAuthStore } from '@/presentation/stores/authStore';
import { saveDevicePending } from '@/shared/utils/devicePending';
import { OidcCallbackPage } from '../OidcCallbackPage';

const { getMe, attemptRefresh } = vi.hoisted(() => ({ getMe: vi.fn(), attemptRefresh: vi.fn() }));

vi.mock('@/infrastructure/api/authApi', () => ({ authApi: { getMe } }));

const account = {
  id: 'acc-1',
  username: 'alice',
  plan: 'free',
  limits: { maxTriggers: 5, rpm: 60, retention: '7d', isUnlimited: false },
  createdAt: '2026-01-01T00:00:00Z',
};

const LoginProbe = () => <p data-testid="login">{useLocation().search}</p>;

const renderPage = () =>
  render(
    <MemoryRouter initialEntries={['/auth/callback']}>
      <Routes>
        <Route path="/auth/callback" element={<OidcCallbackPage />} />
        <Route path="/" element={<p data-testid="home" />} />
        <Route path="/device" element={<p data-testid="device" />} />
        <Route path="/auth/login" element={<LoginProbe />} />
      </Routes>
    </MemoryRouter>,
  );


beforeEach(() => {
  vi.clearAllMocks();
  sessionStorage.clear();
  useAuthStore.setState({ account: null, accessToken: null, attemptRefresh });
});

describe('OidcCallbackPage', () => {
  it('refreshes the session, loads the account and goes home', async () => {
    attemptRefresh.mockResolvedValue(true);
    getMe.mockResolvedValue(account);
    renderPage();

    expect(await screen.findByTestId('home')).toBeInTheDocument();
    expect(attemptRefresh).toHaveBeenCalledTimes(1);
    expect(useAuthStore.getState().account).toEqual(account);
  });

  it('goes to the login page with oidc_failed when the refresh fails', async () => {
    attemptRefresh.mockResolvedValue(false);
    renderPage();

    expect(await screen.findByTestId('login')).toHaveTextContent('?error=oidc_failed');
    expect(getMe).not.toHaveBeenCalled();
  });

  it('keeps the session and goes home when the account cannot be loaded', async () => {
    attemptRefresh.mockResolvedValue(true);
    getMe.mockRejectedValue(new Error('boom'));
    renderPage();

    expect(await screen.findByTestId('home')).toBeInTheDocument();
    expect(screen.queryByTestId('login')).not.toBeInTheDocument();
  });

  it('resumes the device login page when a code is waiting', async () => {
    saveDevicePending('WDJB-MJHT');
    attemptRefresh.mockResolvedValue(true);
    getMe.mockResolvedValue(account);
    renderPage();

    expect(await screen.findByTestId('device')).toBeInTheDocument();
    expect(screen.queryByTestId('home')).not.toBeInTheDocument();
  });
});
