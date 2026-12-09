import { QueryClient, QueryClientProvider } from '@tanstack/react-query';
import { fireEvent, render, screen } from '@testing-library/react';
import { MemoryRouter } from 'react-router-dom';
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
    vi.fn().mockResolvedValue(new Response(JSON.stringify(body), { status }));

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
    vi.fn().mockResolvedValue(new Response(JSON.stringify(body), { status }));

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

  it('shows email taken error on 409 email_taken', async () => {
    fillAndSubmitRegister(reply(409, { error: 'email_taken', message: 'email taken' }));
    expect(await screen.findByText('This email is already in use.')).toBeInTheDocument();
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
