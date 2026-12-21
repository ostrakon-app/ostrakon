import { fireEvent, render, screen, waitFor } from '@testing-library/react';
import React from 'react';
import { MemoryRouter, Route, Routes, useLocation } from 'react-router-dom';
import '@/shared/i18n';
import type { Account } from '@/domain/entities/Account';
import { SSEConnectionState } from '@/domain/entities/SSEEvent';
import { OrganizationPage } from '@/presentation/pages/organizations/OrganizationPage';
import { useAuthStore } from '@/presentation/stores/authStore';
import { useSSEStatusStore } from '@/presentation/stores/sseStatusStore';
import { ALL_WORKSPACE_ID, PERSONAL_WORKSPACE_ID, useWorkspaceStore } from '@/presentation/stores/workspaceStore';
import { AppShell } from '../AppShell';

const mocks = vi.hoisted(() => ({
  useGroup: vi.fn(),
  useGroups: vi.fn(),
  useTriggers: vi.fn(),
  useTenants: vi.fn(),
  useTenantRoles: vi.fn(),
  useTenant: vi.fn(),
  useTenantMembers: vi.fn(),
  useTenantInvitations: vi.fn(),
  usePublicTrigger: vi.fn(),
  logout: vi.fn(),
  systemInfo: undefined as { plansEnabled: boolean } | undefined,
  publicTriggersEnabled: true,
}));

vi.mock('@/presentation/hooks/usePublicTriggersEnabled', () => ({
  usePublicTriggersEnabled: () => ({ publicTriggersEnabled: mocks.publicTriggersEnabled, ready: true }),
}));

vi.mock('@/presentation/hooks/useGroups', () => ({
  useGroup: mocks.useGroup,
  useGroups: mocks.useGroups,
}));

vi.mock('@/presentation/hooks/useTriggers', () => ({
  useTriggers: mocks.useTriggers,
}));

vi.mock('@/presentation/hooks/useTenants', () => ({
  useTenants: mocks.useTenants,
  useTenantRoles: mocks.useTenantRoles,
  useTenant: mocks.useTenant,
  useTenantMembers: mocks.useTenantMembers,
  useTenantInvitations: mocks.useTenantInvitations,
}));

vi.mock('@/presentation/hooks/usePublicTriggers', () => ({
  usePublicTrigger: mocks.usePublicTrigger,
}));

vi.mock('@/presentation/hooks/useSystemInfo', () => ({
  useSystemInfo: () => ({ data: mocks.systemInfo, isPending: mocks.systemInfo === undefined }),
}));

vi.mock('@/presentation/hooks/useAuth', () => ({
  useLogout: () => mocks.logout,
}));

vi.mock('@/presentation/components/features/CreateGroupModal', () => ({
  CreateGroupModal: ({ isOpen }: { isOpen: boolean }) =>
    isOpen ? <div data-testid="create-group-modal" /> : null,
}));

// The organization detail tabs are covered by their own tests; only the header
// (role badge + current-workspace indicator) matters here.
vi.mock('@/presentation/pages/organizations/MembersTab', () => ({
  MembersTab: () => <div data-testid="members-tab" />,
}));
vi.mock('@/presentation/pages/organizations/InvitationsTab', () => ({
  InvitationsTab: () => <div data-testid="invitations-tab" />,
}));
vi.mock('@/presentation/pages/organizations/SettingsTab', () => ({
  SettingsTab: () => <div data-testid="settings-tab" />,
}));

const account: Account = {
  id: 'acct-1234-5678',
  plan: 'pro',
  limits: { maxTriggers: 10, rpm: 60, retention: '30d', isUnlimited: false },
  createdAt: '2026-01-01T00:00:00Z',
};

const tenant = {
  id: 'tenant-1',
  name: 'Acme',
  slug: 'acme',
  description: 'Acme org',
  plan: 'pro',
  color: '#f59e0b',
  role: 'owner',
  triggerCount: 0,
  ownerId: 'acct-1234-5678',
  createdAt: '2026-01-01T00:00:00Z',
  updatedAt: '2026-01-01T00:00:00Z',
};

const renderShell = (path = '/dashboard') =>
  render(
    <MemoryRouter initialEntries={[path]}>
      <AppShell>
        <div>{'page content'}</div>
      </AppShell>
    </MemoryRouter>,
  );

const ThrowingPage: React.FC = () => {
  throw new Error('page exploded');
};

// The shell and the organization detail page rendered together, so a workspace
// switch can be observed crossing from one view to the other.
const renderOrgRoute = () =>
  render(
    <MemoryRouter initialEntries={['/orgs/tenant-1']}>
      <Routes>
        <Route
          path="/orgs/:id"
          element={
            <AppShell>
              <OrganizationPage />
            </AppShell>
          }
        />
        <Route
          path="/dashboard"
          element={
            <AppShell>
              <div>{'dashboard'}</div>
            </AppShell>
          }
        />
      </Routes>
    </MemoryRouter>,
  );

const switcherTrigger = (name: RegExp) => screen.getByRole('button', { expanded: false, name });

describe('AppShell', () => {
  beforeEach(() => {
    vi.clearAllMocks();
    mocks.useGroup.mockReturnValue({ data: undefined });
    mocks.useGroups.mockReturnValue({ data: [] });
    mocks.useTriggers.mockReturnValue({ data: [] });
    mocks.useTenants.mockReturnValue({ data: [] });
    mocks.useTenantRoles.mockReturnValue({ 'tenant-1': 'owner' });
    mocks.useTenant.mockReturnValue({ data: undefined });
    mocks.useTenantMembers.mockReturnValue({ data: [] });
    mocks.useTenantInvitations.mockReturnValue({ data: [] });
    mocks.usePublicTrigger.mockReturnValue({ data: undefined });
    mocks.systemInfo = undefined;
    mocks.publicTriggersEnabled = true;
    useWorkspaceStore.setState({ activeWorkspaceId: PERSONAL_WORKSPACE_ID, chosen: true });
  });

  afterEach(() => {
    vi.restoreAllMocks();
    useAuthStore.setState({ account: null });
    useSSEStatusStore.getState().reset();
    useWorkspaceStore.setState({ activeWorkspaceId: PERSONAL_WORKSPACE_ID, chosen: true });
  });

  it('renders the four main navigation entries', () => {
    renderShell();

    const nav = screen.getByRole('navigation', { name: 'Main navigation' });
    const labels = Array.from(nav.querySelectorAll('button')).map((button) =>
      button.textContent?.trim(),
    );

    expect(labels).toEqual(
      expect.arrayContaining(['Overview', 'Events', 'Explore', 'Organizations']),
    );
  });

  it('marks a nav entry active on a nested route', () => {
    renderShell('/orgs/tenant-1');

    expect(screen.getByRole('button', { name: 'Organizations' })).toHaveAttribute(
      'aria-current',
      'page',
    );
    expect(screen.getByRole('button', { name: 'Overview' })).not.toHaveAttribute('aria-current');
  });

  it('prompts to create a group when there is none', () => {
    renderShell();

    const prompt = screen.getByRole('button', { name: 'No groups · Create one' });
    expect(prompt).toBeInTheDocument();

    fireEvent.click(prompt);

    expect(screen.getByTestId('create-group-modal')).toBeInTheDocument();
  });

  it('opens the create-group modal from the groups header', () => {
    renderShell();

    fireEvent.click(screen.getByRole('button', { name: 'New group' }));

    expect(screen.getByTestId('create-group-modal')).toBeInTheDocument();
  });

  it('shows the shortened account id in the footer', () => {
    useAuthStore.setState({ account });

    renderShell();

    expect(screen.getByText('acct-123')).toBeInTheDocument();
  });

  it('keeps the workspace initial legible when a tenant has a colour', () => {
    mocks.useTenants.mockReturnValue({ data: [tenant] });

    renderShell();

    fireEvent.click(screen.getByRole('button', { name: /Personal/ }));

    const option = screen.getByRole('option', { name: /Acme/ });
    const tile = option.querySelector('span') as HTMLElement;

    expect(tile.style.boxShadow).toBe('inset 0 0 0 2px var(--color-chart-2)');
    expect(tile.className).not.toContain('text-primary-fg');
  });

  it('falls back to the primary tile when a workspace has no colour', () => {
    renderShell();

    const switcher = screen.getByRole('button', { name: /Personal/ });
    const tile = switcher.querySelector('span') as HTMLElement;

    expect(tile.className).toContain('bg-primary');
    expect(tile.className).toContain('text-primary-fg');
  });

  it('opens the organizations page from the workspace switcher', () => {
    const LocationProbe: React.FC = () => <div data-testid="location">{useLocation().pathname}</div>;

    render(
      <MemoryRouter initialEntries={['/dashboard']}>
        <AppShell>
          <LocationProbe />
        </AppShell>
      </MemoryRouter>,
    );

    fireEvent.click(screen.getByRole('button', { name: /Personal/ }));
    fireEvent.click(screen.getByRole('button', { name: /Manage organizations/i }));

    expect(screen.getByTestId('location')).toHaveTextContent('/orgs');
  });

  it('keeps the sidebar mounted when the page throws', () => {
    vi.spyOn(console, 'error').mockImplementation(() => {});

    render(
      <MemoryRouter initialEntries={['/dashboard']}>
        <AppShell>
          <ThrowingPage />
        </AppShell>
      </MemoryRouter>,
    );

    expect(screen.getByRole('navigation', { name: 'Main navigation' })).toBeInTheDocument();
    expect(screen.getByRole('alert')).toHaveTextContent('Something went wrong');
  });

  it('keeps the shell mounted on a malformed docs api tag', () => {
    renderShell('/docs/api/%');

    expect(screen.getByRole('navigation', { name: 'Main navigation' })).toBeInTheDocument();
    expect(screen.queryByRole('alert')).not.toBeInTheDocument();
    expect(screen.getByText('%')).toBeInTheDocument();
  });

  it('shows the workspace held in the shared store', () => {
    mocks.useTenants.mockReturnValue({ data: [tenant], isSuccess: true });
    useWorkspaceStore.setState({ activeWorkspaceId: 'tenant-1', chosen: true });

    renderShell();

    expect(switcherTrigger(/Acme/)).toBeInTheDocument();
  });

  it('writes the workspace selected in the switcher to the shared store', () => {
    mocks.useTenants.mockReturnValue({ data: [tenant], isSuccess: true });

    renderShell();

    fireEvent.click(switcherTrigger(/Personal/));
    fireEvent.click(screen.getByRole('option', { name: /Acme/ }));

    expect(useWorkspaceStore.getState().activeWorkspaceId).toBe('tenant-1');
  });

  it('reflects an organization page switch in the sidebar switcher', () => {
    mocks.useTenants.mockReturnValue({ data: [tenant], isSuccess: true });
    mocks.useTenant.mockReturnValue({ data: tenant, isLoading: false });

    renderOrgRoute();

    expect(switcherTrigger(/Personal/)).toBeInTheDocument();

    fireEvent.click(screen.getByRole('button', { name: /switch to this workspace/i }));

    expect(switcherTrigger(/Acme/)).toBeInTheDocument();
    expect(screen.getByText('Current workspace')).toBeInTheDocument();
  });

  it('falls back to the default workspace when the stored one is not listed', async () => {
    mocks.useTenants.mockReturnValue({ data: [tenant], isSuccess: true });
    useWorkspaceStore.setState({ activeWorkspaceId: 'tenant-gone', chosen: true });

    renderShell();

    await waitFor(() =>
      expect(useWorkspaceStore.getState().activeWorkspaceId).toBe(ALL_WORKSPACE_ID),
    );
    expect(switcherTrigger(/All workspaces/)).toBeInTheDocument();
  });

  it('falls back to Personal when the stored workspace is gone and no organization is left', async () => {
    mocks.useTenants.mockReturnValue({ data: [], isSuccess: true });
    useWorkspaceStore.setState({ activeWorkspaceId: 'tenant-gone', chosen: true });

    renderShell();

    await waitFor(() =>
      expect(useWorkspaceStore.getState().activeWorkspaceId).toBe(PERSONAL_WORKSPACE_ID),
    );
  });

  it('defaults to All workspaces when the account belongs to an organization', async () => {
    mocks.useTenants.mockReturnValue({ data: [tenant], isSuccess: true });
    useWorkspaceStore.setState({ activeWorkspaceId: PERSONAL_WORKSPACE_ID, chosen: false });

    renderShell();

    await waitFor(() =>
      expect(useWorkspaceStore.getState().activeWorkspaceId).toBe(ALL_WORKSPACE_ID),
    );
    expect(switcherTrigger(/All workspaces/)).toHaveTextContent('Everything you can access');
  });

  it('defaults to Personal when the account has no organization', async () => {
    mocks.useTenants.mockReturnValue({ data: [], isSuccess: true });
    useWorkspaceStore.setState({ activeWorkspaceId: ALL_WORKSPACE_ID, chosen: false });

    renderShell();

    await waitFor(() =>
      expect(useWorkspaceStore.getState().activeWorkspaceId).toBe(PERSONAL_WORKSPACE_ID),
    );
  });

  it('keeps a persisted Personal choice over the All default', () => {
    mocks.useTenants.mockReturnValue({ data: [tenant], isSuccess: true });
    useWorkspaceStore.setState({ activeWorkspaceId: PERSONAL_WORKSPACE_ID, chosen: true });

    renderShell();

    expect(useWorkspaceStore.getState().activeWorkspaceId).toBe(PERSONAL_WORKSPACE_ID);
    expect(switcherTrigger(/Personal/)).toBeInTheDocument();
  });

  it('lists All, Personal, then organizations with their role, then the manage entry', () => {
    mocks.systemInfo = { plansEnabled: true };
    mocks.useTenants.mockReturnValue({ data: [tenant], isSuccess: true });
    useWorkspaceStore.setState({ activeWorkspaceId: ALL_WORKSPACE_ID, chosen: true });

    renderShell();
    fireEvent.click(switcherTrigger(/All workspaces/));

    const options = screen.getAllByRole('option');
    expect(options.map((option) => option.textContent)).toEqual([
      'All workspacesEverything you can access',
      'BCPersonalfree',
      'ACAcmeOwner',
    ]);
    expect(options[0]).toHaveAttribute('aria-selected', 'true');
    expect(options[1]).toHaveAttribute('aria-selected', 'false');
    expect(screen.getByRole('button', { name: /Manage organizations/i })).toBeInTheDocument();
  });

  describe('Explore link', () => {
    const exploreLink = () => screen.queryAllByRole('link', { name: /^Explore$/ }).length +
      screen.queryAllByRole('button', { name: /^Explore$/ }).length;

    it('is shown when the instance serves public triggers', () => {
      mocks.publicTriggersEnabled = true;

      renderShell();

      expect(exploreLink()).toBeGreaterThan(0);
    });

    it('is hidden when the instance disables public triggers', () => {
      mocks.publicTriggersEnabled = false;

      renderShell();

      expect(exploreLink()).toBe(0);
    });
  });

  describe('plan UI', () => {
    const usageBar = () => screen.queryByText(/events this month/i);

    it('is shown when the instance has plans', () => {
      mocks.systemInfo = { plansEnabled: true };

      renderShell();

      expect(usageBar()).toBeInTheDocument();
    });

    it('is hidden on a community instance', () => {
      mocks.systemInfo = { plansEnabled: false };

      renderShell();

      expect(usageBar()).not.toBeInTheDocument();
    });

    it('is hidden while the system info has not loaded (no flash of SaaS UI)', () => {
      mocks.systemInfo = undefined;

      renderShell();

      expect(usageBar()).not.toBeInTheDocument();
    });

    it('does not label the personal workspace with a plan on a community instance', () => {
      mocks.systemInfo = { plansEnabled: false };
      mocks.useTenants.mockReturnValue({ data: [tenant], isSuccess: true });
      useWorkspaceStore.setState({ activeWorkspaceId: ALL_WORKSPACE_ID, chosen: true });

      renderShell();
      fireEvent.click(switcherTrigger(/All workspaces/));

      expect(screen.getAllByRole('option').map((option) => option.textContent)).toEqual([
        'All workspacesEverything you can access',
        'BCPersonalYour own triggers',
        'ACAcmeOwner',
      ]);
    });
  });

  it.each([
    [SSEConnectionState.CONNECTED, 'border-success/40'],
    [SSEConnectionState.CONNECTING, 'border-warning/40'],
    [SSEConnectionState.ERROR, 'border-error/40'],
    [SSEConnectionState.DISCONNECTED, 'border-border'],
  ])('colours the live badge border for %s', (state, expected) => {
    useSSEStatusStore.setState({ streams: { 'stream-1': state } });

    renderShell();

    const badge = screen.getByTitle(
      state === SSEConnectionState.CONNECTED
        ? 'Live'
        : state === SSEConnectionState.CONNECTING
          ? 'Connecting...'
          : state === SSEConnectionState.ERROR
            ? 'Error'
            : 'Offline',
    );

    expect(badge.className).toContain(expected);
  });

  it('hides the live badge when no stream is open', () => {
    renderShell();

    expect(screen.queryByTitle('Offline')).not.toBeInTheDocument();
    expect(screen.queryByTitle('Error')).not.toBeInTheDocument();
  });

  it('shows Offline for an opened stream that is disconnected', () => {
    useSSEStatusStore.setState({ streams: { 'stream-1': SSEConnectionState.DISCONNECTED } });

    renderShell();

    expect(screen.getByTitle('Offline')).toBeInTheDocument();
  });
});
