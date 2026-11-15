import { act, fireEvent, render, screen } from '@testing-library/react';
import React from 'react';
import '@/shared/i18n';
import { ApiKeysPage } from '../ApiKeysPage';

const { deleteMutate } = vi.hoisted(() => ({ deleteMutate: vi.fn() }));

vi.mock('@/presentation/hooks/useApiKeys', () => ({
  useApiKeys: () => ({
    data: [
      {
        id: 'sk_live_abc123',
        name: 'nas-cron',
        scopes: ['trigger:read:*'],
        createdAt: '2026-01-01T00:00:00Z',
      },
    ],
    isLoading: false,
  }),
  useDeleteApiKey: () => ({ mutate: deleteMutate, isPending: false }),
}));

vi.mock('@/presentation/components/features/settings', () => ({
  CreateKeyModal: () => null,
}));

describe('ApiKeysPage', () => {
  beforeEach(() => {
    deleteMutate.mockClear();
  });

  it('shows the key prefix in its own column', () => {
    render(<ApiKeysPage />);

    expect(screen.getByText('Key')).toBeInTheDocument();
    expect(screen.getByText('sk_live_abc123')).toBeInTheDocument();
  });

  it('revokes a key through an inline two-step confirm', () => {
    render(<ApiKeysPage />);

    fireEvent.click(screen.getByRole('button', { name: 'Revoke' }));

    const confirm = screen.getByRole('button', { name: 'Revoke' });
    expect(screen.queryByRole('dialog')).not.toBeInTheDocument();
    expect(confirm).toHaveFocus();
    expect(confirm.closest('[aria-live="polite"]')).not.toBeNull();
    expect(deleteMutate).not.toHaveBeenCalled();

    fireEvent.click(confirm);
    expect(deleteMutate).toHaveBeenCalledWith('sk_live_abc123', expect.any(Object));
  });

  it('disarms the inline confirm after a timeout', () => {
    vi.useFakeTimers();
    try {
      render(<ApiKeysPage />);

      fireEvent.click(screen.getByRole('button', { name: 'Revoke' }));
      expect(screen.getByRole('button', { name: 'Cancel' })).toBeInTheDocument();

      act(() => {
        vi.advanceTimersByTime(5000);
      });

      expect(screen.queryByRole('button', { name: 'Cancel' })).not.toBeInTheDocument();
    } finally {
      vi.useRealTimers();
    }
  });
});
