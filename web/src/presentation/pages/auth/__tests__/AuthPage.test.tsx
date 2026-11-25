import { QueryClient, QueryClientProvider } from '@tanstack/react-query';
import { fireEvent, render, screen } from '@testing-library/react';
import { MemoryRouter } from 'react-router-dom';
import '@/shared/i18n';
import { AuthPage } from '../AuthPage';

const NOTICE = 'Your account is being deleted. This is permanent.';

const renderAt = (url: string) =>
  render(
    <QueryClientProvider client={new QueryClient()}>
      <MemoryRouter initialEntries={[url]}>
        <AuthPage mode="login" />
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
    expect(screen.getByLabelText(/OSP/)).toBeInTheDocument();
  });
});

describe('AuthPage login failures', () => {
  const submitWith = async (fetchMock: ReturnType<typeof vi.fn>) => {
    vi.stubGlobal('fetch', fetchMock);
    renderAt('/auth/login');
    fireEvent.change(document.getElementById('osp-login')!, { target: { value: 'some-osp' } });
    fireEvent.submit(document.querySelector('form')!);
  };
  const reply = (status: number) =>
    vi.fn().mockResolvedValue(
      new Response(JSON.stringify({ error: 'x', message: 'x' }), { status }),
    );

  afterEach(() => vi.unstubAllGlobals());

  it('keeps the credentials message on 401', async () => {
    await submitWith(reply(401));
    expect(await screen.findByText('Login failed. Check your OSP.')).toBeInTheDocument();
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

  it('shows the same unavailable message when registration hits a 500', async () => {
    vi.stubGlobal('fetch', reply(500));
    render(
      <QueryClientProvider client={new QueryClient()}>
        <MemoryRouter initialEntries={['/auth/login']}>
          <AuthPage mode="register" />
        </MemoryRouter>
      </QueryClientProvider>,
    );
    fireEvent.click(screen.getByRole('button', { name: 'Create Account' }));
    fireEvent.click(screen.getByRole('button', { name: 'Generate New Account' }));
    expect(
      await screen.findByText('Server unavailable, try again in a moment.'),
    ).toBeInTheDocument();
  });
});

describe('AuthPage password manager hint', () => {
  it('pairs the OSP with the ostrakon-user hidden username', () => {
    renderAt('/auth/login');
    const username = document.querySelector<HTMLInputElement>('input[name="username"]');
    expect(username).not.toBeNull();
    expect(username!.value).toBe('ostrakon-user');
  });
});
