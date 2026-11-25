import { fireEvent, render, screen, waitFor } from '@testing-library/react';
import React from 'react';
import '@/shared/i18n';
import type { TenantMember } from '@/domain/entities/Tenant';
import { MembersTab } from '../MembersTab';

const mocks = vi.hoisted(() => ({
  useTenantMembers: vi.fn(),
  removeMember: vi.fn(),
  updateRole: vi.fn(),
}));

vi.mock('@/presentation/hooks/useTenants', () => ({
  useTenantMembers: mocks.useTenantMembers,
  useRemoveTenantMember: () => ({ mutateAsync: mocks.removeMember, isPending: false }),
  useUpdateMemberRole: () => ({ mutateAsync: mocks.updateRole, isPending: false }),
}));

vi.mock('sonner', () => ({ toast: { success: vi.fn(), error: vi.fn() } }));

const renderTab = () =>
  render(<MembersTab tenantId="tenant-1" role="owner" onInvite={() => undefined} />);

describe('MembersTab', () => {
  beforeEach(() => {
    vi.clearAllMocks();
  });

  it('shows the display name first and keeps the account id with its copy button as secondary info', async () => {
    const accountId = '0b9f2c1e-7d34-4a5b-8c6d-1e2f3a4b5c6d';
    const member: TenantMember = {
      id: 'member-1',
      tenantId: 'tenant-1',
      accountId,
      name: 'Ada Lovelace',
      role: 'member',
      joinedAt: '2026-01-01T00:00:00Z',
    };
    mocks.useTenantMembers.mockReturnValue({ data: [member], isLoading: false });
    Object.defineProperty(navigator, 'clipboard', {
      value: { writeText: vi.fn().mockResolvedValue(undefined) },
      configurable: true,
    });

    renderTab();

    expect(screen.getByText('Ada Lovelace')).toHaveClass('font-medium');
    const id = screen.getByText(accountId);
    expect(id).toHaveClass('font-mono');
    expect(id).toHaveClass('text-text-secondary');
    fireEvent.click(screen.getByRole('button', { name: 'Copy account ID' }));
    await waitFor(() => expect(navigator.clipboard.writeText).toHaveBeenCalledWith(accountId));
  });

  it('shows the name and email, with the id as secondary info', () => {
    const member: TenantMember = {
      id: 'member-1',
      tenantId: 'tenant-1',
      accountId: 'account-1',
      name: 'Ada Lovelace',
      email: 'ada@example.com',
      role: 'member',
      joinedAt: '2026-01-01T00:00:00Z',
    };
    mocks.useTenantMembers.mockReturnValue({ data: [member], isLoading: false });

    renderTab();

    expect(screen.getByText('Ada Lovelace')).toBeInTheDocument();
    expect(screen.getByText('ada@example.com')).toBeInTheDocument();
    expect(screen.getByText('account-1')).toHaveClass('text-text-secondary');
  });

  it('shows the full account id in monospace as the primary identity when the member has no name or email', async () => {
    const accountId = '0b9f2c1e-7d34-4a5b-8c6d-1e2f3a4b5c6d';
    const member: TenantMember = {
      id: 'member-1',
      tenantId: 'tenant-1',
      accountId,
      role: 'member',
      joinedAt: '2026-01-01T00:00:00Z',
    };
    mocks.useTenantMembers.mockReturnValue({ data: [member], isLoading: false });
    Object.defineProperty(navigator, 'clipboard', {
      value: { writeText: vi.fn().mockResolvedValue(undefined) },
      configurable: true,
    });

    renderTab();

    expect(screen.getByText(accountId)).toHaveClass('font-mono');
    fireEvent.click(screen.getByRole('button', { name: 'Copy account ID' }));
    await waitFor(() => expect(navigator.clipboard.writeText).toHaveBeenCalledWith(accountId));
  });

  it('falls back to the email when the payload has no name', () => {
    const member: TenantMember = {
      id: 'member-1',
      tenantId: 'tenant-1',
      accountId: '0b9f2c1e-7d34-4a5b-8c6d-1e2f3a4b5c6d',
      email: 'ada@example.com',
      role: 'member',
      joinedAt: '2026-01-01T00:00:00Z',
    };
    mocks.useTenantMembers.mockReturnValue({ data: [member], isLoading: false });

    renderTab();

    expect(screen.getByText('ada@example.com')).toBeInTheDocument();
    expect(screen.queryByRole('button', { name: 'Copy account ID' })).not.toBeInTheDocument();
  });
});
