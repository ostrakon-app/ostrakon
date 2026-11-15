import { fireEvent, render, screen } from '@testing-library/react';
import React from 'react';
import { MemoryRouter, useLocation } from 'react-router-dom';
import '@/shared/i18n';
import type { Account } from '@/domain/entities/Account';
import { SSEConnectionState } from '@/domain/entities/SSEEvent';
import { useAuthStore } from '@/presentation/stores/authStore';
import { useSSEStatusStore } from '@/presentation/stores/sseStatusStore';
import { AppShell } from '../AppShell';

const mocks = vi.hoisted(() => ({
  useGroup: vi.fn(),
  useGroups: vi.fn(),
  useTriggers: vi.fn(),
  useTenants: vi.fn(),
  useTenant: vi.fn(),
  usePublicTrigger: vi.fn(),
  logout: vi.fn(),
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
  useTenant: mocks.useTenant,
}));

vi.mock('@/presentation/hooks/usePublicTriggers', () => ({
  usePublicTrigger: mocks.usePublicTrigger,
}));

vi.mock('@/presentation/hooks/useAuth', () => ({
  useLogout: () => mocks.logout,
}));

vi.mock('@/presentation/components/features/CreateGroupModal', () => ({
  CreateGroupModal: ({ isOpen }: { isOpen: boolean }) =>
    isOpen ? <div data-testid="create-group-modal" /> : null,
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
  plan: 'pro',
  color: '#f59e0b',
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

describe('AppShell', () => {
  beforeEach(() => {
    vi.clearAllMocks();
    mocks.useGroup.mockReturnValue({ data: undefined });
    mocks.useGroups.mockReturnValue({ data: [] });
    mocks.useTriggers.mockReturnValue({ data: [] });
    mocks.useTenants.mockReturnValue({ data: [] });
    mocks.useTenant.mockReturnValue({ data: undefined });
    mocks.usePublicTrigger.mockReturnValue({ data: undefined });
  });

  afterEach(() => {
    vi.restoreAllMocks();
    useAuthStore.setState({ account: null });
    useSSEStatusStore.getState().reset();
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

    expect(tile.style.boxShadow).toBe('inset 0 0 0 2px #f59e0b');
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
});
