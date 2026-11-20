import { fireEvent, render, screen, waitFor } from '@testing-library/react';
import React from 'react';
import { MemoryRouter } from 'react-router-dom';
import '@/shared/i18n';
import type { Tenant, TenantRole } from '@/domain/entities/Tenant';
import { SettingsTab } from '../SettingsTab';

const mocks = vi.hoisted(() => ({
  updateTenant: vi.fn(),
  deleteTenant: vi.fn(),
  leaveTenant: vi.fn(),
}));

vi.mock('@/presentation/hooks/useTenants', () => ({
  useUpdateTenant: () => ({ mutateAsync: mocks.updateTenant, isPending: false }),
  useDeleteTenant: () => ({ mutateAsync: mocks.deleteTenant, isPending: false }),
  useLeaveTenant: () => ({ mutateAsync: mocks.leaveTenant, isPending: false }),
}));

vi.mock('sonner', () => ({ toast: { success: vi.fn(), error: vi.fn() } }));

const tenant: Tenant = {
  id: 'tenant-1',
  name: 'Acme',
  slug: 'acme',
  description: 'Acme org',
  color: '#3b82f6',
  triggerCount: 4,
  ownerId: 'account-1',
  plan: 'free',
  createdAt: '2026-01-01T00:00:00Z',
  updatedAt: '2026-01-01T00:00:00Z',
};

const renderTab = (role: TenantRole = 'owner') =>
  render(
    <MemoryRouter>
      <SettingsTab tenantId="tenant-1" tenant={tenant} role={role} />
    </MemoryRouter>,
  );

describe('SettingsTab', () => {
  beforeEach(() => {
    vi.clearAllMocks();
    mocks.updateTenant.mockResolvedValue(tenant);
    Element.prototype.scrollIntoView = vi.fn();
  });

  it('renders the section nav for an owner', () => {
    renderTab();

    expect(screen.getByRole('button', { name: 'General' })).toBeInTheDocument();
    expect(screen.getByRole('button', { name: 'Your membership' })).toBeInTheDocument();
    expect(screen.getByRole('button', { name: 'Danger zone' })).toBeInTheDocument();
  });

  it('scrolls to the section when a nav item is clicked', () => {
    renderTab();

    fireEvent.click(screen.getByRole('button', { name: 'Danger zone' }));

    expect(Element.prototype.scrollIntoView).toHaveBeenCalled();
  });

  it('hides the danger zone from admins', () => {
    renderTab('admin');

    expect(screen.queryByRole('button', { name: 'Danger zone' })).not.toBeInTheDocument();
    expect(screen.queryByRole('button', { name: /delete organization/i })).not.toBeInTheDocument();
  });

  it('shows the organization colour picker and saves the picked colour', async () => {
    renderTab();

    expect(screen.getByRole('radio', { name: 'Blue' })).toHaveAttribute('aria-checked', 'true');

    fireEvent.click(screen.getByRole('radio', { name: 'Purple' }));
    fireEvent.click(screen.getByRole('button', { name: 'Save changes' }));

    await waitFor(() =>
      expect(mocks.updateTenant).toHaveBeenCalledWith({
        tenantId: 'tenant-1',
        data: { name: 'Acme', description: 'Acme org', color: '#a855f7' },
      }),
    );
  });

  it('clears the colour with an empty string', async () => {
    renderTab();

    fireEvent.click(screen.getByRole('button', { name: 'No color' }));
    fireEvent.click(screen.getByRole('button', { name: 'Save changes' }));

    await waitFor(() =>
      expect(mocks.updateTenant).toHaveBeenCalledWith({
        tenantId: 'tenant-1',
        data: { name: 'Acme', description: 'Acme org', color: '' },
      }),
    );
    expect(screen.queryByRole('button', { name: 'No color' })).not.toBeInTheDocument();
  });

  it('does not send the colour when it is unchanged', async () => {
    renderTab();

    fireEvent.click(screen.getByRole('button', { name: 'Save changes' }));

    await waitFor(() =>
      expect(mocks.updateTenant).toHaveBeenCalledWith({
        tenantId: 'tenant-1',
        data: { name: 'Acme', description: 'Acme org' },
      }),
    );
  });

  it('keeps the delete dialog open and names the conflicting triggers on a 409', async () => {
    mocks.deleteTenant.mockRejectedValue(
      Object.assign(new Error('Trigger name conflict'), {
        status: 409,
        data: { error: 'trigger_name_conflict', names: ['signups', 'deploys'] },
      }),
    );
    renderTab();

    fireEvent.click(screen.getByRole('button', { name: 'Delete organization' }));
    fireEvent.click(screen.getByRole('button', { name: 'Delete' }));

    expect(await screen.findByText(/signups, deploys/)).toBeInTheDocument();
    expect(screen.getByRole('button', { name: 'Delete' })).toBeInTheDocument();
  });

  it('does not render the transfer-triggers section', () => {
    renderTab();

    expect(screen.queryByText('Transfer trigger')).not.toBeInTheDocument();
  });
});
