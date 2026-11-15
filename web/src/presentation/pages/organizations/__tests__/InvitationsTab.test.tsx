import { fireEvent, render, screen, waitFor, within } from '@testing-library/react';
import React from 'react';
import '@/shared/i18n';
import type { TenantInvitation } from '@/domain/entities/Tenant';
import { InvitationsTab } from '../InvitationsTab';

const mocks = vi.hoisted(() => ({
  useTenantInvitations: vi.fn(),
  createInvitation: vi.fn(),
  revokeInvitation: vi.fn(),
}));

vi.mock('@/presentation/hooks/useTenants', () => ({
  useTenantInvitations: mocks.useTenantInvitations,
  useCreateTenantInvitation: () => ({ mutateAsync: mocks.createInvitation, isPending: false }),
  useRevokeTenantInvitation: () => ({ mutateAsync: mocks.revokeInvitation, isPending: false }),
}));

vi.mock('sonner', () => ({ toast: { success: vi.fn(), error: vi.fn() } }));

const invitation: TenantInvitation = {
  id: 'invitation-1',
  tenantId: 'tenant-1',
  token: 'full-token-123',
  tokenPreview: 'full-tok',
  role: 'member',
  createdAt: '2026-01-01T00:00:00Z',
  createdBy: 'account-1',
  expiresAt: '2099-01-01T00:00:00Z',
};

const renderTab = () =>
  render(<InvitationsTab tenantId="tenant-1" role="owner" />);

describe('InvitationsTab', () => {
  beforeEach(() => {
    vi.clearAllMocks();
    Object.defineProperty(navigator, 'clipboard', {
      value: { writeText: vi.fn().mockResolvedValue(undefined) },
      configurable: true,
    });
  });

  it('copies the invitation link from the row actions', async () => {
    mocks.useTenantInvitations.mockReturnValue({ data: [invitation], isLoading: false });

    renderTab();

    fireEvent.click(screen.getByRole('button', { name: 'Copy invite link' }));

    await waitFor(() =>
      expect(navigator.clipboard.writeText).toHaveBeenCalledWith(
        `${window.location.origin}/#/invitations/full-token-123`,
      ),
    );
  });

  it('disables the row copy action when the list only exposes a token preview', () => {
    mocks.useTenantInvitations.mockReturnValue({
      data: [{ ...invitation, token: '' }],
      isLoading: false,
    });

    renderTab();

    expect(screen.getByRole('button', { name: 'Copy invite link' })).toBeDisabled();
  });

  it('renders the role as capitalised text rather than a pill', () => {
    mocks.useTenantInvitations.mockReturnValue({ data: [invitation], isLoading: false });

    renderTab();

    const role = within(screen.getByRole('table')).getByText('Member');
    expect(role).toHaveClass('capitalize');
    expect(role).not.toHaveClass('rounded-full');
  });
});
