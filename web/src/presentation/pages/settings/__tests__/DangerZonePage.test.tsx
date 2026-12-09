import { QueryClient, QueryClientProvider } from '@tanstack/react-query';
import { fireEvent, render, screen, waitFor } from '@testing-library/react';
import { MemoryRouter, Route, Routes, useLocation } from 'react-router-dom';
import '@/shared/i18n';
import type { HttpError } from '@/infrastructure/api/httpClient';
import { useAuthStore } from '@/presentation/stores/authStore';
import { DangerZonePage } from '../DangerZonePage';

const { deleteAccount } = vi.hoisted(() => ({ deleteAccount: vi.fn() }));

vi.mock('@/infrastructure/api/authApi', () => ({ authApi: { deleteAccount } }));

const LoginProbe = () => {
  const { pathname, search } = useLocation();
  return <div>{`login page ${pathname}${search}`}</div>;
};

const httpError = (status: number): HttpError => Object.assign(new Error('boom'), { status });

const renderPage = () =>
  render(
    <QueryClientProvider client={new QueryClient()}>
      <MemoryRouter initialEntries={['/settings/danger']}>
      <Routes>
        <Route path="/settings/danger" element={<DangerZonePage />} />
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
});
