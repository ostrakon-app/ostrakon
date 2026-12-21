import { fireEvent, render, screen } from '@testing-library/react';
import React from 'react';
import { Link, MemoryRouter } from 'react-router-dom';
import '@/shared/i18n';
import { Breadcrumbs } from '../Breadcrumbs';

const mocks = vi.hoisted(() => ({
  useGroup: vi.fn(),
  useGroups: vi.fn(),
  useTriggers: vi.fn(),
  usePublicTrigger: vi.fn(),
  useTenant: vi.fn(),
  publicTriggersEnabled: true,
  featuresReady: true,
}));

vi.mock('@/presentation/hooks/usePublicTriggersEnabled', () => ({
  usePublicTriggersEnabled: () => ({ publicTriggersEnabled: mocks.publicTriggersEnabled, ready: mocks.featuresReady }),
}));

vi.mock('@/presentation/hooks/useGroups', () => ({
  useGroup: mocks.useGroup,
  useGroups: mocks.useGroups,
}));

vi.mock('@/presentation/hooks/useTriggers', () => ({
  useTriggers: mocks.useTriggers,
}));

vi.mock('@/presentation/hooks/usePublicTriggers', () => ({
  usePublicTrigger: mocks.usePublicTrigger,
}));

vi.mock('@/presentation/hooks/useTenants', () => ({
  useTenant: mocks.useTenant,
}));

const renderAt = (path: string) =>
  render(
    <MemoryRouter initialEntries={[path]}>
      <Breadcrumbs />
    </MemoryRouter>,
  );

describe('Breadcrumbs', () => {
  beforeEach(() => {
    vi.clearAllMocks();
    mocks.useGroup.mockReturnValue({ data: undefined });
    mocks.useGroups.mockReturnValue({ data: [] });
    mocks.useTriggers.mockReturnValue({ data: [] });
    mocks.usePublicTrigger.mockReturnValue({ data: undefined });
    mocks.useTenant.mockReturnValue({ data: undefined });
    mocks.publicTriggersEnabled = true;
    mocks.featuresReady = true;
  });

  it('renders nothing on the dashboard', () => {
    const { container } = renderAt('/dashboard');

    expect(container).toBeEmptyDOMElement();
  });

  it('derives the trail from the route for the top-level pages', () => {
    renderAt('/events');
    expect(screen.getByText('Events')).toBeInTheDocument();

    renderAt('/explore');
    expect(screen.getByText('Explore')).toBeInTheDocument();

    renderAt('/orgs');
    expect(screen.getByText('Organizations')).toBeInTheDocument();
  });

  it('appends the public trigger name under Explore', () => {
    mocks.usePublicTrigger.mockReturnValue({ data: { name: 'Global Clicker' } });

    renderAt('/explore/trigger-1');

    expect(screen.getByText('Explore')).toBeInTheDocument();
    expect(screen.getByText('Global Clicker')).toBeInTheDocument();
    expect(screen.getByText('/')).toBeInTheDocument();
  });

  it('does not look up the public trigger when the instance disables public triggers', () => {
    mocks.publicTriggersEnabled = false;

    renderAt('/explore/trigger-1');

    expect(mocks.usePublicTrigger).toHaveBeenLastCalledWith('');
  });

  it('does not look up the public trigger while the features are pending', () => {
    mocks.featuresReady = false;

    renderAt('/explore/trigger-1');

    expect(mocks.usePublicTrigger).toHaveBeenLastCalledWith('');
  });

  it('shows the group name, and its settings sub-page', () => {
    mocks.useGroup.mockReturnValue({ data: { id: 'group-1', name: 'Homelab' } });

    const detail = renderAt('/group/group-1');
    expect(screen.getByText('Homelab')).toBeInTheDocument();
    detail.unmount();

    renderAt('/group/group-1/settings');
    expect(screen.getByText('Homelab')).toBeInTheDocument();
    expect(screen.getByText('Settings')).toBeInTheDocument();
  });

  it('shows the parent group then the trigger name', () => {
    mocks.useGroups.mockReturnValue({ data: [{ id: 'group-1', name: 'Homelab' }] });
    mocks.useTriggers.mockReturnValue({
      data: [{ id: 'trigger-1', name: 'nas-cron', groupId: 'group-1' }],
    });

    renderAt('/trigger/trigger-1');

    expect(screen.getByText('Homelab')).toBeInTheDocument();
    expect(screen.getByText('nas-cron')).toBeInTheDocument();
  });

  it('shows the organization name under Organizations', () => {
    mocks.useTenant.mockReturnValue({ data: { id: 'tenant-1', name: 'Acme' } });

    renderAt('/orgs/tenant-1');

    expect(screen.getByText('Organizations')).toBeInTheDocument();
    expect(screen.getByText('Acme')).toBeInTheDocument();
  });

  it('shows the API section under Docs', () => {
    renderAt('/docs/api/Triggers');

    expect(screen.getByText('Docs')).toBeInTheDocument();
    expect(screen.getByText('Triggers')).toBeInTheDocument();
  });

  it('shows the settings sub-page label', () => {
    renderAt('/settings/account');

    expect(screen.getByText('Settings')).toBeInTheDocument();
    expect(screen.getByText('Profile')).toBeInTheDocument();
  });

  it('drops the crumb while its name is still loading', () => {
    renderAt('/explore/trigger-1');

    expect(screen.getByText('Explore')).toBeInTheDocument();
    expect(screen.queryByText('/')).not.toBeInTheDocument();
  });

  it('does not crash on a malformed percent-encoded api tag', () => {
    expect(() => renderAt('/docs/api/%')).not.toThrow();

    expect(screen.getByText('Docs')).toBeInTheDocument();
    expect(screen.getByText('%')).toBeInTheDocument();
  });

  it('labels the trail and marks the current page', () => {
    renderAt('/events');

    const nav = screen.getByRole('navigation', { name: 'Breadcrumb' });
    expect(nav).toBeInTheDocument();
    expect(screen.getByText('Events')).toHaveAttribute('aria-current', 'page');
  });

  it('marks only the last crumb as the current page', () => {
    mocks.useTenant.mockReturnValue({ data: { id: 'tenant-1', name: 'Acme' } });

    renderAt('/orgs/tenant-1');

    expect(screen.getByText('Acme')).toHaveAttribute('aria-current', 'page');
    expect(screen.getByText('Organizations')).not.toHaveAttribute('aria-current');
  });

  it('follows navigation instead of keeping the previous trail', () => {
    mocks.useGroup.mockReturnValue({ data: { id: 'group-1', name: 'Homelab' } });

    render(
      <MemoryRouter initialEntries={['/group/group-1']}>
        <Breadcrumbs />
        <Link to="/dashboard">{'go'}</Link>
      </MemoryRouter>,
    );

    expect(screen.getByText('Homelab')).toBeInTheDocument();

    fireEvent.click(screen.getByText('go'));

    expect(screen.queryByText('Homelab')).not.toBeInTheDocument();
  });
});
