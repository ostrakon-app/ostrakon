import { render, screen, within } from '@testing-library/react';
import React from 'react';
import { MemoryRouter } from 'react-router-dom';
import '@/shared/i18n';
import type { Tenant } from '@/domain/entities/Tenant';
import { OrganizationsPage } from '../OrganizationsPage';

const mocks = vi.hoisted(() => ({
  useTenantsOverview: vi.fn(),
  createTenant: vi.fn(),
}));

vi.mock('@/presentation/hooks/useTenants', () => ({
  useTenantsOverview: mocks.useTenantsOverview,
  useCreateTenant: () => ({ mutateAsync: mocks.createTenant, isPending: false }),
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

const renderPage = () =>
  render(
    <MemoryRouter>
      <OrganizationsPage />
    </MemoryRouter>,
  );

describe('OrganizationsPage', () => {
  beforeEach(() => {
    vi.clearAllMocks();
  });

  it('renders the Triggers column with the tenant trigger count', () => {
    mocks.useTenantsOverview.mockReturnValue({
      overview: [{ tenant, role: 'owner', memberCount: 3, triggerCount: 4 }],
      isLoading: false,
    });

    renderPage();

    expect(screen.getByRole('columnheader', { name: 'Triggers' })).toBeInTheDocument();
    expect(screen.getByText('4')).toBeInTheDocument();
  });

  it('paints the organization avatar with the tenant colour at 28px', () => {
    mocks.useTenantsOverview.mockReturnValue({
      overview: [{ tenant, role: 'owner', memberCount: 3, triggerCount: 4 }],
      isLoading: false,
    });

    renderPage();

    const avatar = screen.getByText('AC');
    expect(avatar).toHaveClass('size-7');
    expect(avatar.style.backgroundColor).toBe('var(--color-chart-3)');
  });

  it('renders the empty state as a row inside the table', () => {
    mocks.useTenantsOverview.mockReturnValue({ overview: [], isLoading: false });

    renderPage();

    const table = screen.getByRole('table');
    expect(within(table).getByText('You are not a member of any organization yet.')).toBeInTheDocument();
  });
});
