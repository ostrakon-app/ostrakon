import { QueryClient, QueryClientProvider } from '@tanstack/react-query';
import { fireEvent, render, screen, waitFor } from '@testing-library/react';
import { MemoryRouter } from 'react-router-dom';
import '@/shared/i18n';
import type { Account } from '@/domain/entities/Account';
import type { HttpError } from '@/infrastructure/api/httpClient';
import { useAuthStore } from '@/presentation/stores/authStore';
import { AccountPage } from '../AccountPage';

const { updateDisplayName } = vi.hoisted(() => ({ updateDisplayName: vi.fn() }));

vi.mock('@/infrastructure/api/authApi', () => ({ authApi: { updateDisplayName } }));
vi.mock('sonner', () => ({ toast: { success: vi.fn(), error: vi.fn() } }));

const account = (displayName?: string): Account => ({
  id: '0b9f2c1e-7d34-4a5b-8c6d-1e2f3a4b5c6d',
  plan: 'free',
  limits: { maxTriggers: 5, rpm: 100, retention: '7 days', isUnlimited: false },
  createdAt: '2026-01-01T00:00:00Z',
  displayName,
});

const renderPage = () =>
  render(
    <QueryClientProvider client={new QueryClient()}>
      <MemoryRouter>
        <AccountPage />
      </MemoryRouter>
    </QueryClientProvider>,
  );

const httpError = (status: number): HttpError => Object.assign(new Error('boom'), { status });

beforeEach(() => {
  vi.clearAllMocks();
  useAuthStore.setState({ account: account() });
});

describe('AccountPage display name', () => {
  it('saves the typed name and stores the returned account', async () => {
    updateDisplayName.mockResolvedValue(account('Alice'));
    renderPage();

    const save = screen.getByRole('button', { name: 'Save' });
    expect(save).toBeDisabled();
    fireEvent.change(screen.getByLabelText('Display name'), { target: { value: '  Alice ' } });
    fireEvent.click(save);

    await waitFor(() => expect(updateDisplayName).toHaveBeenCalledWith('Alice'));
    await waitFor(() => expect(useAuthStore.getState().account?.displayName).toBe('Alice'));
  });

  it('prefills the saved name and clears it with an empty string', async () => {
    useAuthStore.setState({ account: account('Alice') });
    updateDisplayName.mockResolvedValue(account());
    renderPage();

    expect(screen.getByLabelText('Display name')).toHaveValue('Alice');
    fireEvent.click(screen.getByRole('button', { name: 'Remove name' }));

    await waitFor(() => expect(updateDisplayName).toHaveBeenCalledWith(''));
    await waitFor(() => expect(useAuthStore.getState().account?.displayName).toBeUndefined());
  });

  it('shows the format hint when the API refuses the name', async () => {
    updateDisplayName.mockRejectedValue(httpError(400));
    renderPage();

    fireEvent.change(screen.getByLabelText('Display name'), { target: { value: 'a@b' } });
    fireEvent.click(screen.getByRole('button', { name: 'Save' }));

    expect(await screen.findByRole('alert')).toHaveTextContent('1 to 20 characters');
  });

  it('hides the remove button when no name is set', () => {
    renderPage();
    expect(screen.queryByRole('button', { name: 'Remove name' })).not.toBeInTheDocument();
  });
});
