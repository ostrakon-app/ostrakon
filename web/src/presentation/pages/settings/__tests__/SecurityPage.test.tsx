import { fireEvent, render, screen, within } from '@testing-library/react';
import React from 'react';
import '@/shared/i18n';
import { SecurityPage } from '../SecurityPage';

const { revokeMutate, fetchNextPage, refetchSessions, state } = vi.hoisted(() => ({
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
  useRotateOsp: () => ({ mutate: vi.fn(), isPending: false }),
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
