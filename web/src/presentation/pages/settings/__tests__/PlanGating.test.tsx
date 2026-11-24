import { QueryClient, QueryClientProvider } from '@tanstack/react-query';
import { render, screen } from '@testing-library/react';
import { MemoryRouter, Route, Routes } from 'react-router-dom';
import '@/shared/i18n';
import type { Account } from '@/domain/entities/Account';
import { SettingsSidebar } from '@/presentation/components/features/settings/SettingsSidebar';
import { useAuthStore } from '@/presentation/stores/authStore';
import { AccountPage } from '../AccountPage';
import { PlanRoute } from '../PlanRoute';

const mocks = vi.hoisted(() => ({ state: { plansEnabled: false, ready: true } }));

vi.mock('@/presentation/hooks/usePlansEnabled', () => ({ usePlansEnabled: () => mocks.state }));
vi.mock('../PlanPage', () => ({ PlanPage: () => <div>{'plan page'}</div> }));
vi.mock('sonner', () => ({ toast: { success: vi.fn(), error: vi.fn() } }));

const account: Account = {
  id: '0b9f2c1e-7d34-4a5b-8c6d-1e2f3a4b5c6d',
  plan: 'free',
  limits: { maxTriggers: 5, rpm: 100, retention: '7 days', isUnlimited: false },
  createdAt: '2026-01-01T00:00:00Z',
};

const renderAt = (path: string, element: React.ReactNode) =>
  render(
    <QueryClientProvider client={new QueryClient()}>
      <MemoryRouter initialEntries={[path]}>
        <Routes>
          <Route path="/settings/plan" element={<PlanRoute />} />
          <Route path="/settings/account" element={<div>{'account page'}</div>} />
          <Route path="*" element={element} />
        </Routes>
      </MemoryRouter>
    </QueryClientProvider>,
  );

beforeEach(() => {
  mocks.state = { plansEnabled: false, ready: true };
  useAuthStore.setState({ account });
});

describe('settings sidebar', () => {
  it('lists the plan entry when plans are enabled', () => {
    mocks.state = { plansEnabled: true, ready: true };

    renderAt('/settings/security', <SettingsSidebar />);

    expect(screen.getByRole('button', { name: 'Plan & usage' })).toBeInTheDocument();
  });

  it('has no plan entry on a community instance', () => {
    renderAt('/settings/security', <SettingsSidebar />);

    expect(screen.queryByRole('button', { name: 'Plan & usage' })).not.toBeInTheDocument();
    expect(screen.getByRole('button', { name: 'Security' })).toBeInTheDocument();
  });

  it('has no plan entry while the system info loads', () => {
    mocks.state = { plansEnabled: false, ready: false };

    renderAt('/settings/security', <SettingsSidebar />);

    expect(screen.queryByRole('button', { name: 'Plan & usage' })).not.toBeInTheDocument();
  });
});

describe('plan route', () => {
  it('shows the plan page when plans are enabled', () => {
    mocks.state = { plansEnabled: true, ready: true };

    renderAt('/settings/plan', null);

    expect(screen.getByText('plan page')).toBeInTheDocument();
  });

  it('sends a community instance to the account page', () => {
    renderAt('/settings/plan', null);

    expect(screen.queryByText('plan page')).not.toBeInTheDocument();
    expect(screen.getByText('account page')).toBeInTheDocument();
  });

  it('renders nothing, and does not redirect, until the system info is known', () => {
    mocks.state = { plansEnabled: false, ready: false };

    renderAt('/settings/plan', null);

    expect(screen.queryByText('plan page')).not.toBeInTheDocument();
    expect(screen.queryByText('account page')).not.toBeInTheDocument();
  });
});

describe('account page plan label', () => {
  it('shows the plan and its details link when plans are enabled', () => {
    mocks.state = { plansEnabled: true, ready: true };

    renderAt('/account', <AccountPage />);

    expect(screen.getByText(/Plan: free/)).toBeInTheDocument();
  });

  it('shows no plan on a community instance', () => {
    renderAt('/account', <AccountPage />);

    expect(screen.queryByText(/Plan: free/)).not.toBeInTheDocument();
  });
});
