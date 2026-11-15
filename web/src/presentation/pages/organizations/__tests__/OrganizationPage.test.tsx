import { fireEvent, render, screen } from '@testing-library/react';
import React from 'react';
import { MemoryRouter, Route, Routes } from 'react-router-dom';
import '@/shared/i18n';
import type { TenantInvitation, TenantMember, TenantWithRole } from '@/domain/entities/Tenant';
import { PERSONAL_WORKSPACE_ID, useWorkspaceStore } from '@/presentation/stores/workspaceStore';
import { OrganizationPage } from '../OrganizationPage';

const mocks = vi.hoisted(() => ({
  useTenant: vi.fn(),
  useTenantMembers: vi.fn(),
  useTenantInvitations: vi.fn(),
}));

vi.mock('@/presentation/hooks/useTenants', () => ({
  useTenant: mocks.useTenant,
  useTenantMembers: mocks.useTenantMembers,
  useTenantInvitations: mocks.useTenantInvitations,
}));

vi.mock('../MembersTab', () => ({ MembersTab: () => <div data-testid="members-tab" /> }));
vi.mock('../SettingsTab', () => ({ SettingsTab: () => <div data-testid="settings-tab" /> }));
vi.mock('../InvitationsTab', () => ({ InvitationsTab: () => <div data-testid="invitations-tab" /> }));

const tenant: TenantWithRole = {
  id: 'tenant-1',
  name: 'Acme',
  slug: 'acme',
  description: 'Acme org',
  color: '#3b82f6',
  triggerCount: 4,
  role: 'owner',
  ownerId: 'account-1',
  plan: 'free',
  createdAt: '2026-01-01T00:00:00Z',
  updatedAt: '2026-01-01T00:00:00Z',
};

const members: TenantMember[] = [
  {
    id: 'member-1',
    tenantId: 'tenant-1',
    accountId: 'account-1',
    role: 'owner',
    joinedAt: '2026-01-01T00:00:00Z',
  },
  {
    id: 'member-2',
    tenantId: 'tenant-1',
    accountId: 'account-2',
    role: 'member',
    joinedAt: '2026-01-02T00:00:00Z',
  },
];

const invitations: TenantInvitation[] = [
  {
    id: 'invitation-1',
    tenantId: 'tenant-1',
    token: '',
    tokenPreview: 'abc12345',
    role: 'member',
    createdAt: '2026-01-01T00:00:00Z',
    createdBy: 'account-1',
    expiresAt: '2099-01-01T00:00:00Z',
  },
  {
    id: 'invitation-2',
    tenantId: 'tenant-1',
    token: '',
    tokenPreview: 'def67890',
    role: 'viewer',
    createdAt: '2026-01-01T00:00:00Z',
    createdBy: 'account-1',
    expiresAt: '2099-01-01T00:00:00Z',
  },
  {
    id: 'invitation-3',
    tenantId: 'tenant-1',
    token: '',
    tokenPreview: 'ghi13579',
    role: 'admin',
    createdAt: '2026-01-01T00:00:00Z',
    createdBy: 'account-1',
    expiresAt: '2099-01-01T00:00:00Z',
  },
];

const renderPage = () =>
  render(
    <MemoryRouter initialEntries={['/orgs/tenant-1']}>
      <Routes>
        <Route path="/orgs/:id" element={<OrganizationPage />} />
      </Routes>
    </MemoryRouter>,
  );

describe('OrganizationPage', () => {
  beforeEach(() => {
    vi.clearAllMocks();
    useWorkspaceStore.setState({ activeWorkspaceId: PERSONAL_WORKSPACE_ID });
    mocks.useTenant.mockReturnValue({ data: tenant, isLoading: false });
    mocks.useTenantMembers.mockReturnValue({ data: members });
    mocks.useTenantInvitations.mockReturnValue({ data: invitations });
  });

  it('shows members and triggers in the subtitle', () => {
    renderPage();

    expect(screen.getByText('2 members')).toBeInTheDocument();
    expect(screen.getByText('4 triggers')).toBeInTheDocument();
  });

  it('offers to switch workspace when the organization is not current', () => {
    renderPage();

    fireEvent.click(screen.getByRole('button', { name: /switch to this workspace/i }));

    expect(useWorkspaceStore.getState().activeWorkspaceId).toBe('tenant-1');
  });

  it('marks the organization as the current workspace', () => {
    useWorkspaceStore.setState({ activeWorkspaceId: 'tenant-1' });

    renderPage();

    expect(screen.getByText('Current workspace')).toBeInTheDocument();
    expect(
      screen.queryByRole('button', { name: /switch to this workspace/i }),
    ).not.toBeInTheDocument();
  });

  it('shows the invitation count on the invitations tab', () => {
    renderPage();

    expect(screen.getByRole('tab', { name: /invitations/i })).toHaveTextContent('3');
  });
});
