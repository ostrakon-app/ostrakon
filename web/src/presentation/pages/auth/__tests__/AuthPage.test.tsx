import { QueryClient, QueryClientProvider } from '@tanstack/react-query';
import { fireEvent, render, screen, waitFor } from '@testing-library/react';
import { HashRouter, MemoryRouter } from 'react-router-dom';
import '@/shared/i18n';
import { AuthPage } from '../AuthPage';

const NOTICE = 'Your account is being deleted. This is permanent.';

const renderAt = (url: string, mode: 'login' | 'register' = 'login') =>
  render(
    <QueryClientProvider client={new QueryClient()}>
      <MemoryRouter initialEntries={[url]}>
        <AuthPage mode={mode} />
      </MemoryRouter>
    </QueryClientProvider>,
  );

describe('AuthPage deleted notice', () => {
  it('shows the notice with ?deleted=1', () => {
    renderAt('/auth/login?deleted=1');
    expect(screen.getByRole('status')).toHaveTextContent(NOTICE);
  });

  it('shows nothing without the param', () => {
    renderAt('/auth/login');
    expect(screen.queryByText(NOTICE)).not.toBeInTheDocument();
  });

  it.each(['0', 'true', '', '1x', '<b>1</b>'])('ignores a forged value %j', (value) => {
    renderAt(`/auth/login?deleted=${encodeURIComponent(value)}`);
    expect(screen.queryByText(NOTICE)).not.toBeInTheDocument();
  });

  it('can be dismissed and leaves the login form usable', () => {
    renderAt('/auth/login?deleted=1');
    fireEvent.click(screen.getByRole('button', { name: 'Dismiss' }));
    expect(screen.queryByText(NOTICE)).not.toBeInTheDocument();
    expect(screen.getByLabelText('Username or email')).toBeInTheDocument();
    expect(screen.getByLabelText('Password')).toBeInTheDocument();
  });
});

describe('AuthPage login failures', () => {
  const submitWith = async (fetchMock: ReturnType<typeof vi.fn>) => {
    vi.stubGlobal('fetch', fetchMock);
    renderAt('/auth/login');
    fireEvent.change(document.getElementById('login-identifier')!, {
      target: { value: 'alice' },
    });
    fireEvent.change(document.getElementById('login-password')!, {
      target: { value: 'correct-horse-battery' },
    });
    fireEvent.submit(document.querySelector('form')!);
  };
  const reply = (status: number, body: Record<string, string> = { error: 'x', message: 'x' }) =>
    vi.fn(async () => new Response(JSON.stringify(body), { status }));

  afterEach(() => vi.unstubAllGlobals());

  it('keeps the credentials message on 401', async () => {
    await submitWith(reply(401));
    expect(await screen.findByText('Invalid username, email, or password.')).toBeInTheDocument();
  });

  it('says the server is unavailable on 500', async () => {
    await submitWith(reply(500));
    expect(
      await screen.findByText('Server unavailable, try again in a moment.'),
    ).toBeInTheDocument();
  });

  it('says the server is unavailable on a network error', async () => {
    await submitWith(vi.fn().mockRejectedValue(new TypeError('Failed to fetch')));
    expect(
      await screen.findByText('Server unavailable, try again in a moment.'),
    ).toBeInTheDocument();
  });

  it('shows the rate-limit message on 429', async () => {
    await submitWith(reply(429));
    expect(await screen.findByText('Too many attempts, try again later.')).toBeInTheDocument();
  });
});

describe('AuthPage registration', () => {
  const fillAndSubmitRegister = (fetchMock: ReturnType<typeof vi.fn>) => {
    vi.stubGlobal('fetch', fetchMock);
    renderAt('/auth/register', 'register');
    fireEvent.change(document.getElementById('register-username')!, {
      target: { value: 'alice' },
    });
    fireEvent.change(document.getElementById('register-email')!, {
      target: { value: 'alice@example.com' },
    });
    fireEvent.change(document.getElementById('register-password')!, {
      target: { value: 'correct-horse-battery' },
    });
    fireEvent.change(document.getElementById('register-confirm-password')!, {
      target: { value: 'correct-horse-battery' },
    });
    fireEvent.submit(document.querySelector('form')!);
  };
  const reply = (status: number, body: Record<string, string>) =>
    vi.fn(async () => new Response(JSON.stringify(body), { status }));

  afterEach(() => vi.unstubAllGlobals());

  it('shows a mismatch error when confirm password differs', () => {
    renderAt('/auth/register', 'register');
    fireEvent.change(document.getElementById('register-password')!, {
      target: { value: 'correct-horse-battery' },
    });
    fireEvent.change(document.getElementById('register-confirm-password')!, {
      target: { value: 'different-password' },
    });
    expect(screen.getByText('Passwords do not match.')).toBeInTheDocument();
  });

  it('shows username taken error on 409 username_taken', async () => {
    fillAndSubmitRegister(reply(409, { error: 'username_taken', message: 'username taken' }));
    expect(await screen.findByText('This username is already taken.')).toBeInTheDocument();
  });

  it('shows the generic conflict message on 409 registration_conflict', async () => {
    fillAndSubmitRegister(reply(409, { error: 'registration_conflict', message: 'conflict' }));
    expect(
      await screen.findByText('An account cannot be created with these details.'),
    ).toBeInTheDocument();
  });

  it('shows the unavailable message when registration hits a 500', async () => {
    fillAndSubmitRegister(reply(500, { error: 'internal', message: 'boom' }));
    expect(
      await screen.findByText('Server unavailable, try again in a moment.'),
    ).toBeInTheDocument();
  });
});

describe('AuthPage password manager inputs', () => {
  it('renders username and current-password autocomplete fields on login', () => {
    renderAt('/auth/login');
    const username = document.querySelector<HTMLInputElement>('input[name="username"]');
    const password = document.querySelector<HTMLInputElement>('input[name="password"]');
    expect(username).not.toBeNull();
    expect(username!.autocomplete).toBe('username');
    expect(password).not.toBeNull();
    expect(password!.autocomplete).toBe('current-password');
  });
});

describe('AuthPage OIDC', () => {
  const providers = [
    { id: 'keycloak', name: 'Keycloak', start_url: 'https://o.test/api/v1/auth/oidc/keycloak/start' },
    { id: 'github', name: 'GitHub', start_url: 'https://o.test/api/v1/auth/oidc/github/start' },
  ];
  const stubProviders = (body: unknown, status = 200) =>
    vi.stubGlobal(
      'fetch',
      vi.fn(async () => new Response(JSON.stringify(body), { status })),
    );

  afterEach(() => vi.unstubAllGlobals());

  it('renders no provider button when the instance has none', async () => {
    stubProviders([]);
    renderAt('/auth/login');

    await waitFor(() => expect(fetch).toHaveBeenCalled());
    expect(screen.queryByText(/Continue with/)).not.toBeInTheDocument();
    expect(screen.getByLabelText('Username or email')).toBeInTheDocument();
  });

  it('keeps the password form when the providers cannot be fetched', async () => {
    stubProviders({ error: 'x' }, 500);
    renderAt('/auth/login');

    await waitFor(() => expect(fetch).toHaveBeenCalled());
    expect(screen.queryByText(/Continue with/)).not.toBeInTheDocument();
    expect(screen.getByLabelText('Username or email')).toBeInTheDocument();
  });

  it.each(['login', 'register'] as const)('links one button per provider to its start_url in %s mode', async (mode) => {
    stubProviders(providers);
    renderAt(`/auth/${mode}`, mode);

    const keycloak = await screen.findByRole('link', { name: 'Continue with Keycloak' });
    expect(keycloak).toHaveAttribute('href', providers[0].start_url);
    expect(screen.getByRole('link', { name: 'Continue with GitHub' })).toHaveAttribute(
      'href',
      providers[1].start_url,
    );
  });

  it('shows the message of a whitelisted ?error= code', () => {
    stubProviders([]);
    renderAt('/auth/login?error=registration_conflict');

    expect(screen.getByRole('alert')).toHaveTextContent('cannot be created with these details');
  });

  it.each(['<script>alert(1)</script>', 'oidc_already_linked', 'nope'])(
    'shows the generic message for the unlisted login code %j and never the raw value',
    (value) => {
      stubProviders([]);
      renderAt(`/auth/login?error=${encodeURIComponent(value)}`);

      const alert = screen.getByRole('alert');
      expect(alert).toHaveTextContent('Sign-in with your provider failed. Please try again.');
      expect(document.body.innerHTML).not.toContain('script');
      expect(alert).not.toHaveTextContent(value);
    },
  );

  afterEach(() => window.history.replaceState(null, '', '/'));

  it('reads ?error= from the hash route the API redirects to', () => {
    stubProviders([]);
    window.history.replaceState(null, '', '/#/auth/login?error=oidc_failed');
    render(
      <QueryClientProvider client={new QueryClient()}>
        <HashRouter>
          <AuthPage mode="login" />
        </HashRouter>
      </QueryClientProvider>,
    );

    expect(screen.getByRole('alert')).toHaveTextContent(
      'Sign-in with your provider failed. Please try again.',
    );
    expect(window.location.hash).toBe('#/auth/login');
  });
});
