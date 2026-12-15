import { QueryClient, QueryClientProvider } from '@tanstack/react-query';
import { fireEvent, render, screen, waitFor } from '@testing-library/react';
import { Link, MemoryRouter, Route, Routes, useLocation } from 'react-router-dom';
import '@/shared/i18n';
import { AuthPage } from '@/presentation/pages/auth/AuthPage';
import { DangerZonePage } from '@/presentation/pages/settings/DangerZonePage';
import { useAuthStore } from '@/presentation/stores/authStore';
import { RouterErrorBoundary } from '../App';

// These mount the same wrapper App puts around its routes. Page tests render a page
// alone, so they cannot see a wrapper that remounts the page when a page strips its
// own query param.

const SearchProbe = () => <div data-testid="search">{useLocation().search}</div>;

const Boom = () => {
  throw new Error('boom');
};

const renderRoutes = (entry: string) =>
  render(
    <QueryClientProvider client={new QueryClient()}>
      <MemoryRouter initialEntries={[entry]}>
        <RouterErrorBoundary>
          <Routes>
            <Route path="/auth/login" element={<><AuthPage mode="login" /><SearchProbe /></>} />
            <Route path="/settings/danger" element={<><DangerZonePage /><SearchProbe /></>} />
            <Route path="/boom" element={<><Boom /></>} />
            <Route
              path="/ok"
              element={<><h1>{'Fine page'}</h1><Link to="/boom">{'go boom'}</Link></>}
            />
          </Routes>
        </RouterErrorBoundary>
      </MemoryRouter>
    </QueryClientProvider>,
  );

beforeEach(() => {
  vi.stubGlobal('fetch', vi.fn(async () => new Response('[]', { status: 200 })));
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

afterEach(() => vi.unstubAllGlobals());

describe('RouterErrorBoundary', () => {
  it('keeps the login error message after AuthPage strips ?error= from the URL', async () => {
    renderRoutes('/auth/login?error=oidc_failed');

    await waitFor(() => expect(screen.getByTestId('search')).toHaveTextContent(/^$/));
    expect(screen.getByRole('alert')).toHaveTextContent(
      'Sign-in with your provider failed. Please try again.',
    );
  });

  it('keeps a settings message after the page strips ?error= from the URL', async () => {
    renderRoutes('/settings/danger?error=oidc_stepup_failed');

    await waitFor(() => expect(screen.getByTestId('search')).toHaveTextContent(/^$/));
    expect(screen.getByRole('alert')).toHaveTextContent('The confirmation failed.');
  });

  it('still resets the fallback when the user navigates to another page', async () => {
    vi.spyOn(console, 'error').mockImplementation(() => {});
    renderRoutes('/ok');
    fireEvent.click(screen.getByRole('link', { name: 'go boom' }));
    expect(await screen.findByRole('alert')).toHaveTextContent('Something went wrong');

    fireEvent.click(screen.getByRole('link', { name: 'Go to dashboard' }));
    // /dashboard has no route here: the boundary must have remounted (no alert left).
    await waitFor(() => expect(screen.queryByRole('alert')).not.toBeInTheDocument());
  });
});
