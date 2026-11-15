import { QueryClient, QueryClientProvider } from '@tanstack/react-query';
import { fireEvent, render, screen, waitFor } from '@testing-library/react';
import React from 'react';
import { MemoryRouter, Route, Routes } from 'react-router-dom';
import '@/shared/i18n';
import type { Group } from '@/domain/entities/Group';
import type { TriggerWithStats } from '@/domain/entities/Trigger';
import { GroupSettingsPage } from '../GroupSettingsPage';

const mocks = vi.hoisted(() => ({
  useGroup: vi.fn(),
  updateGroup: vi.fn(),
  deleteGroup: vi.fn(),
  useTriggers: vi.fn(),
  updateTrigger: vi.fn(),
}));

vi.mock('@/presentation/hooks/useGroups', () => ({
  GROUPS_QUERY_KEY: ['groups'],
  useGroup: mocks.useGroup,
  useUpdateGroup: () => ({ mutateAsync: mocks.updateGroup, isPending: false }),
  useDeleteGroup: () => ({ mutateAsync: mocks.deleteGroup, isPending: false }),
}));

vi.mock('@/presentation/hooks/useTriggers', () => ({
  useTriggers: mocks.useTriggers,
  useUpdateTrigger: () => ({ mutateAsync: mocks.updateTrigger, isPending: false }),
}));

vi.mock('sonner', () => ({ toast: { success: vi.fn(), error: vi.fn() } }));

const group: Group = {
  id: 'group-1',
  name: 'Homelab',
  color: '#3b82f6',
  icon: 'folder',
  ownerType: 'account',
  ownerId: 'account-1',
  triggerCount: 1,
  totalEvents: 120,
  createdAt: '2026-01-01T00:00:00Z',
  updatedAt: '2026-01-01T00:00:00Z',
};

const makeTrigger = (overrides: Partial<TriggerWithStats>): TriggerWithStats => ({
  id: 'trigger-1',
  name: 'nas-cron',
  slug: null,
  color: '#22c55e',
  tags: [],
  accountId: 'account-1',
  createdAt: '2026-01-01T00:00:00Z',
  allowPublicEvents: false,
  eventMode: 'both',
  maxBatchSize: null,
  totalEvents: 100,
  groupId: 'group-1',
  count: 0,
  trend: [],
  buckets: [],
  totalTriggers: '0',
  colorClass: '',
  bgClass: '',
  strokeColor: '#4ade80',
  icon: 'bolt',
  ...overrides,
});

const queryClient = new QueryClient();

const ui = () => (
  <QueryClientProvider client={queryClient}>
    <MemoryRouter initialEntries={['/group/group-1/settings']}>
      <Routes>
        <Route path="/group/:id/settings" element={<GroupSettingsPage />} />
      </Routes>
    </MemoryRouter>
  </QueryClientProvider>
);

const renderPage = () => render(ui());

describe('GroupSettingsPage', () => {
  beforeEach(() => {
    vi.clearAllMocks();
    mocks.useGroup.mockReturnValue({ data: group, isLoading: false });
    mocks.useTriggers.mockReturnValue({
      data: [
        makeTrigger({ id: 'trigger-1', name: 'nas-cron' }),
        makeTrigger({ id: 'trigger-2', name: 'ungrouped-cron', groupId: null }),
      ],
      isLoading: false,
    });
    mocks.updateGroup.mockResolvedValue(group);
    mocks.updateTrigger.mockResolvedValue(undefined);
  });

  it('renders the icon picker with the current group icon selected', () => {
    renderPage();

    expect(screen.getByRole('radio', { name: 'Folder' })).toHaveAttribute('aria-checked', 'true');
    expect(screen.getByRole('radio', { name: 'Server' })).toHaveAttribute('aria-checked', 'false');
  });

  it('saves the picked icon and color', async () => {
    renderPage();

    fireEvent.click(screen.getByRole('radio', { name: 'Server' }));
    fireEvent.click(screen.getByRole('radio', { name: 'Purple' }));
    fireEvent.click(screen.getByRole('button', { name: 'Save changes' }));

    await waitFor(() =>
      expect(mocks.updateGroup).toHaveBeenCalledWith({
        id: 'group-1',
        data: { name: 'Homelab', color: '#a855f7', icon: 'server' },
      }),
    );
  });

  it('re-seeds the form from the saved group', async () => {
    mocks.updateGroup.mockResolvedValue({ ...group, name: 'Homelab' });
    const view = renderPage();

    const nameInput = screen.getByRole('textbox');
    fireEvent.change(nameInput, { target: { value: '  Homelab  ' } });
    expect(nameInput).toHaveValue('  Homelab  ');

    fireEvent.click(screen.getByRole('button', { name: 'Save changes' }));

    await waitFor(() => expect(nameInput).toHaveValue('Homelab'));

    mocks.useGroup.mockReturnValue({ data: { ...group, name: 'Homelab' }, isLoading: false });
    view.rerender(ui());

    await waitFor(() => expect(nameInput).toHaveValue('Homelab'));
  });

  it('adds an ungrouped trigger to the group', async () => {
    renderPage();

    fireEvent.click(screen.getByRole('button', { name: /ungrouped-cron/i }));

    await waitFor(() =>
      expect(mocks.updateTrigger).toHaveBeenCalledWith({
        id: 'trigger-2',
        data: { group_id: 'group-1' },
      }),
    );
  });

  it('removes a member trigger from the group', async () => {
    renderPage();

    fireEvent.click(screen.getByRole('button', { name: 'Remove' }));

    await waitFor(() =>
      expect(mocks.updateTrigger).toHaveBeenCalledWith({
        id: 'trigger-1',
        data: { group_id: null },
      }),
    );
  });
});
