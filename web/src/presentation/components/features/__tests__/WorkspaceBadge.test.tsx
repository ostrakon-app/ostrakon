import { render, screen } from '@testing-library/react';
import React from 'react';
import '@/shared/i18n';
import { useAuthStore } from '@/presentation/stores/authStore';
import { WorkspaceBadge } from '../WorkspaceBadge';

describe('WorkspaceBadge', () => {
  beforeEach(() => {
    useAuthStore.setState({
      account: {
        id: 'acct-1',
        plan: 'free',
        limits: { maxTriggers: 5, rpm: 10, retention: '30d', isUnlimited: false },
        createdAt: '2026-01-01T00:00:00Z',
      },
    });
  });

  afterEach(() => {
    useAuthStore.setState({ account: null });
  });

  it('shows the organization name for a tenant-owned item', () => {
    render(<WorkspaceBadge ownerType="tenant" ownerId="org-1" ownerName="Acme" />);

    expect(screen.getByText('Acme')).toBeInTheDocument();
  });

  it('shows Personal for an item owned by the account', () => {
    render(<WorkspaceBadge ownerType="account" ownerId="acct-1" />);

    expect(screen.getByText('Personal')).toBeInTheDocument();
  });

  it('shows Shared for an item owned by another account', () => {
    render(<WorkspaceBadge ownerType="account" ownerId="acct-2" />);

    expect(screen.getByText('Shared')).toBeInTheDocument();
  });
});
