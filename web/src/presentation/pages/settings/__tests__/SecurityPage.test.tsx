import { fireEvent, render, screen, waitFor, within } from '@testing-library/react';
import React from 'react';
import '@/shared/i18n';
import { useAuthStore } from '@/presentation/stores/authStore';
import { SecurityPage } from '../SecurityPage';

const { changePasswordMutateAsync, revokeMutate, fetchNextPage, refetchSessions, state } =
  vi.hoisted(() => ({
    changePasswordMutateAsync: vi.fn(),
    revokeMutate: vi.fn(),
    fetchNextPage: vi.fn(),
    refetchSessions: vi.fn(),
    state: {
      sessionsError: false,
      sessionsEmpty: false,
      historyError: false,
      historyEmpty: false,
    },
  }));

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
          events: [
            {
              id: 'ev-1',
              eventType: 'login',
              success: false,
              ip: '192.0.2.44',
              device: 'curl/8.4.0',
              createdAt: '2026-11-15T09:00:00Z',
            },
          ],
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
    });
  });

  it('renders sessions with a readable device and flags the current one', () => {
    render(<SecurityPage />);

    expect(screen.getByText('Firefox · Linux')).toBeInTheDocument();
    expect(screen.getByText('Safari · iOS')).toBeInTheDocument();
    expect(screen.getByText('203.0.113.7')).toBeInTheDocument();
    expect(screen.getAllByText('This session')).toHaveLength(1);
    // Only the non-current session can be revoked
    expect(screen.getAllByRole('button', { name: 'Revoke' })).toHaveLength(1);
  });

  it('revokes the chosen session after confirmation', () => {
    render(<SecurityPage />);

    fireEvent.click(screen.getByRole('button', { name: 'Revoke' }));
    expect(revokeMutate).not.toHaveBeenCalled();

    const dialog = screen.getByRole('dialog');
    fireEvent.click(within(dialog).getByRole('button', { name: 'Revoke' }));
    expect(revokeMutate).toHaveBeenCalledWith('sess-other', expect.any(Object));
  });

  it('renders login history and loads the next page', () => {
    render(<SecurityPage />);

    expect(screen.getByText('192.0.2.44')).toBeInTheDocument();
    expect(screen.getByText('Failed')).toBeInTheDocument();
    fireEvent.click(screen.getByRole('button', { name: 'Load more' }));
    expect(fetchNextPage).toHaveBeenCalled();
  });

  it('keeps loaded history pages visible with an inline retry when a later page fails', () => {
    state.historyError = true;
    render(<SecurityPage />);

    expect(screen.getByText('192.0.2.44')).toBeInTheDocument();
    expect(screen.getByText('Could not load more login history.')).toBeInTheDocument();
    expect(screen.queryByRole('button', { name: 'Load more' })).not.toBeInTheDocument();
    expect(screen.queryByText('Could not load your login history. Please try again.')).not.toBeInTheDocument();

    fireEvent.click(screen.getByRole('button', { name: 'Retry' }));
    expect(fetchNextPage).toHaveBeenCalled();
  });

  it('shows the full history error when no page was loaded', () => {
    state.historyError = true;
    state.historyEmpty = true;
    render(<SecurityPage />);

    expect(screen.getByText('Could not load your login history. Please try again.')).toBeInTheDocument();
    expect(screen.queryByText('Could not load more login history.')).not.toBeInTheDocument();
  });

  it('keeps cached sessions visible with an inline retry when a refetch fails', () => {
    state.sessionsError = true;
    render(<SecurityPage />);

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
    render(<SecurityPage />);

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

  it('submits current and new password and clears inputs on success', async () => {
    changePasswordMutateAsync.mockResolvedValue({ success: true });
    render(<SecurityPage />);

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
    await waitFor(() => expect(current.value).toBe(''));
  });

  it('shows an error when the current password is wrong', async () => {
    changePasswordMutateAsync.mockResolvedValue({ success: false, error: 'invalid_credentials' });
    render(<SecurityPage />);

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

  it('hides the password form for passwordless accounts', () => {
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
    render(<SecurityPage />);

    expect(
      screen.getByText('This account does not use password authentication.'),
    ).toBeInTheDocument();
    expect(screen.queryByLabelText('Current password')).not.toBeInTheDocument();
  });
});
