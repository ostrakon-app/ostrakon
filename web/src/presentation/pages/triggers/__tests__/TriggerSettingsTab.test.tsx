import { fireEvent, render, screen, within } from '@testing-library/react';
import React from 'react';
import type { TriggerWithStats } from '@/domain/entities/Trigger';
import type { TriggerAccess } from '@/domain/entities/TriggerAccess';
import { TriggerSettingsTab } from '../TriggerSettingsTab';

const mocks = vi.hoisted(() => ({
  grantAccess: vi.fn(),
  updateTrigger: vi.fn(),
  toastError: vi.fn(),
  useGrantCandidates: vi.fn(),
  plansEnabled: true,
  publicTriggersEnabled: true,
  allowPublicEvents: false,
  isPublic: false,
  setIsPublic: vi.fn(),
}));

vi.mock('@/presentation/hooks/usePlansEnabled', () => ({
  usePlansEnabled: () => ({ plansEnabled: mocks.plansEnabled, ready: true }),
}));

vi.mock('@/presentation/hooks/usePublicTriggersEnabled', () => ({
  usePublicTriggersEnabled: () => ({ publicTriggersEnabled: mocks.publicTriggersEnabled, ready: true }),
}));

vi.mock('react-i18next', () => ({
  useTranslation: () => ({ t: (key: string) => key }),
}));

vi.mock('react-router-dom', () => ({
  useNavigate: () => vi.fn(),
}));

vi.mock('sonner', () => ({
  toast: { success: vi.fn(), error: mocks.toastError },
}));

vi.mock('@/shared/utils/dateFormatter', () => ({
  useDateFormatter: () => ({ format: () => '2026-01-01' }),
}));

vi.mock('@/presentation/stores/authStore', () => ({
  useAuthStore: (selector: (state: { account: { id: string } }) => unknown) =>
    selector({ account: { id: 'acc-self' } }),
}));

vi.mock('@/presentation/viewModels/useEditTriggerViewModel', () => ({
  useEditTriggerViewModel: () => ({
    name: 'Deploys',
    setName: vi.fn(),
    slug: 'deploys',
    setSlug: vi.fn(),
    color: '#3b82f6',
    setColor: vi.fn(),
    description: '',
    setDescription: vi.fn(),
    tags: [],
    tagInput: '',
    setTagInput: vi.fn(),
    handleAddTag: vi.fn(),
    handleRemoveTag: vi.fn(),
    handleSubmit: vi.fn(),
    reset: vi.fn(),
    isLoading: false,
    canSubmit: true,
    isPublic: mocks.isPublic,
    setIsPublic: mocks.setIsPublic,
    allowPublicEvents: mocks.allowPublicEvents,
    setAllowPublicEvents: vi.fn(),
    hourlyLimit: undefined,
    setHourlyLimit: vi.fn(),
    dailyLimit: undefined,
    setDailyLimit: vi.fn(),
    eventMode: 'click',
    setEventMode: vi.fn(),
    maxBatchSize: '',
    setMaxBatchSize: vi.fn(),
    eventModes: [
      { value: 'click', icon: null },
      { value: 'batch', icon: null },
      { value: 'both', icon: null },
    ],
    isMaxBatchSizeValid: true,
    maxBatchSizeMin: 1,
    maxBatchSizeMax: 1000,
  }),
}));

vi.mock('@/presentation/hooks/useTriggerAccess', () => ({
  useTriggerAccess: () => ({ data: accessList, isLoading: false }),
  useGrantAccess: () => ({ mutateAsync: mocks.grantAccess, isPending: false }),
  useRevokeAccess: () => ({ mutateAsync: vi.fn(), isPending: false }),
  useGrantCandidates: mocks.useGrantCandidates,
}));

vi.mock('@/presentation/hooks/useInvitations', () => ({
  useInvitations: () => ({ data: [], isLoading: false }),
  useCreateInvitation: () => ({ mutateAsync: vi.fn(), isPending: false }),
  useDeleteInvitation: () => ({ mutateAsync: vi.fn(), isPending: false }),
}));

vi.mock('@/presentation/hooks/useTenants', () => ({
  useTenants: () => ({ data: [{ id: 'tenant-1', name: 'Homelab' }] }),
}));

vi.mock('@/presentation/hooks/useGroups', () => ({
  useGroups: () => ({ data: [{ id: 'group-1', name: 'Prod', color: '#ff0000' }] }),
  useCreateGroup: () => ({ mutateAsync: vi.fn(), isPending: false }),
}));

vi.mock('@/presentation/hooks/useTriggers', () => ({
  useUpdateTrigger: () => ({ mutate: mocks.updateTrigger, isPending: false }),
  useTransferTrigger: () => ({ mutateAsync: vi.fn(), isPending: false }),
  useDeleteTrigger: () => ({ mutateAsync: vi.fn(), isPending: false }),
}));

const accessList: TriggerAccess[] = [
  {
    id: 'access-1',
    triggerId: 'trigger-1',
    accountId: 'acc-member-123456',
    permissions: ['read'],
    grantedAt: '2026-01-01T00:00:00Z',
    grantedBy: 'acc-self',
  },
];

const candidates = [
  { accountId: 'acc-member-123456', tenantName: 'Homelab' },
  { accountId: 'acc-other-987654', tenantName: 'Homelab' },
];

const buildTrigger = (id: string): TriggerWithStats => ({
  id,
  name: 'Deploys',
  slug: 'deploys',
  color: null,
  tags: [],
  accountId: 'acc-self',
  createdAt: '2026-01-01T00:00:00Z',
  allowPublicEvents: false,
  eventMode: 'click',
  maxBatchSize: null,
  totalEvents: 0,
  groupId: null,
  count: 0,
  trend: [],
  buckets: [],
  totalTriggers: '0',
  colorClass: '',
  bgClass: '',
  strokeColor: '',
  icon: '',
});

const trigger = buildTrigger('trigger-1');

describe('TriggerSettingsTab', () => {
  beforeEach(() => {
    mocks.grantAccess.mockReset();
    mocks.grantAccess.mockResolvedValue({});
    mocks.updateTrigger.mockReset();
    mocks.toastError.mockReset();
    mocks.useGrantCandidates.mockReset();
    mocks.plansEnabled = true;
    mocks.publicTriggersEnabled = true;
    mocks.allowPublicEvents = false;
    mocks.isPublic = false;
    mocks.setIsPublic.mockReset();
    mocks.useGrantCandidates.mockImplementation((enabled: boolean) => ({
      candidates: enabled ? candidates : [],
      isLoading: false,
    }));
    Element.prototype.scrollIntoView = vi.fn();
  });

  it('offers organization members as grant candidates once the access section is opened', () => {
    render(<TriggerSettingsTab trigger={trigger} canManageAccess />);

    // Lazy: the member fan-out must not run before the section is opened.
    expect(mocks.useGrantCandidates).toHaveBeenLastCalledWith(false);
    expect(screen.getByLabelText('settings.access.accountId').tagName).toBe('INPUT');

    fireEvent.click(screen.getByRole('button', { name: 'settings.nav.access' }));

    expect(mocks.useGrantCandidates).toHaveBeenLastCalledWith(true);

    const select = screen.getByRole('combobox', { name: 'settings.access.accountId' });
    fireEvent.click(select);
    expect(
      screen.getByRole('option', { name: 'acc-other-987654 · Homelab' })
    ).toBeInTheDocument();
    // The empty option stays available so the field can be cleared again.
    expect(
      screen.getByRole('option', { name: 'settings.access.accountPlaceholder' })
    ).toBeInTheDocument();
    // The account that already has access is not offered again.
    expect(
      screen.queryByRole('option', { name: 'acc-member-123456 · Homelab' })
    ).not.toBeInTheDocument();
  });

  it('falls back to manual account entry', () => {
    render(<TriggerSettingsTab trigger={trigger} canManageAccess />);

    fireEvent.click(screen.getByRole('button', { name: 'settings.nav.access' }));
    fireEvent.click(screen.getByRole('button', { name: 'settings.access.useManual' }));

    expect(screen.getByLabelText('settings.access.accountId').tagName).toBe('INPUT');
    expect(screen.getByRole('button', { name: 'settings.access.useList' })).toBeInTheDocument();
  });

  it('updates a grant permission through the grant endpoint', () => {
    render(<TriggerSettingsTab trigger={trigger} canManageAccess />);

    const list = screen.getByRole('list');
    fireEvent.click(within(list).getByRole('button', { name: 'permissions.manage.label' }));

    expect(mocks.grantAccess).toHaveBeenCalledWith({
      triggerId: 'trigger-1',
      data: { account_id: 'acc-member-123456', permissions: ['read', 'manage'] },
    });
  });

  it('refuses to remove the last permission of a grant', () => {
    render(<TriggerSettingsTab trigger={trigger} canManageAccess />);

    const list = screen.getByRole('list');
    fireEvent.click(within(list).getByRole('button', { name: 'permissions.read.label' }));

    expect(mocks.grantAccess).not.toHaveBeenCalled();
    expect(mocks.toastError).toHaveBeenCalledWith('settings.access.minOnePermission');
  });

  it('ungroups through the group pills', () => {
    render(<TriggerSettingsTab trigger={trigger} canManageAccess />);

    fireEvent.click(screen.getByRole('radio', { name: 'settings.groupNone' }));

    expect(mocks.updateTrigger).toHaveBeenCalledWith({
      id: 'trigger-1',
      data: { group_id: '' },
    });
  });

  it('sets a group through the group pills', () => {
    render(<TriggerSettingsTab trigger={trigger} canManageAccess />);

    fireEvent.click(screen.getByRole('radio', { name: 'Prod' }));

    expect(mocks.updateTrigger).toHaveBeenCalledWith({
      id: 'trigger-1',
      data: { group_id: 'group-1' },
    });
  });

  it('drops a pending transfer confirmation when the trigger changes', () => {
    const { rerender } = render(<TriggerSettingsTab trigger={trigger} canManageAccess />);

    fireEvent.click(screen.getByRole('combobox', { name: 'settings.ownership.selectTenant' }));
    fireEvent.click(screen.getByRole('option', { name: 'Homelab' }));
    fireEvent.click(screen.getByRole('button', { name: 'settings.ownership.transfer' }));

    expect(screen.getByText('settings.ownership.confirmMessage')).toBeInTheDocument();

    rerender(<TriggerSettingsTab trigger={buildTrigger('trigger-2')} canManageAccess />);

    expect(screen.queryByText('settings.ownership.confirmMessage')).not.toBeInTheDocument();
  });

  it('clears the transfer tenant through the empty option', () => {
    render(<TriggerSettingsTab trigger={trigger} canManageAccess />);

    const select = screen.getByRole('combobox', { name: 'settings.ownership.selectTenant' });
    fireEvent.click(select);
    fireEvent.click(screen.getByRole('option', { name: 'Homelab' }));
    expect(screen.getByRole('button', { name: 'settings.ownership.transfer' })).toBeEnabled();

    fireEvent.click(select);
    fireEvent.click(screen.getByRole('option', { name: 'settings.ownership.selectTenant' }));
    expect(screen.getByRole('button', { name: 'settings.ownership.transfer' })).toBeDisabled();
  });

  it('hides owner-only sections from a manage grantee', () => {
    render(<TriggerSettingsTab trigger={trigger} canManageAccess={false} />);

    expect(screen.queryByRole('button', { name: 'settings.nav.access' })).not.toBeInTheDocument();
    expect(screen.queryByRole('button', { name: 'settings.nav.ownership' })).not.toBeInTheDocument();
    expect(
      screen.queryByRole('button', { name: 'settings.nav.dangerZone' })
    ).not.toBeInTheDocument();
    expect(screen.getByRole('button', { name: 'settings.nav.general' })).toBeInTheDocument();
  });

  describe('public event quota', () => {
    it('is offered when plans are enabled', () => {
      mocks.allowPublicEvents = true;

      render(<TriggerSettingsTab trigger={trigger} canManageAccess />);

      expect(screen.getByText('settings.quota.title')).toBeInTheDocument();
    });

    it('is hidden on a community instance, the API does not apply it', () => {
      mocks.plansEnabled = false;
      mocks.allowPublicEvents = true;

      render(<TriggerSettingsTab trigger={trigger} canManageAccess />);

      expect(screen.queryByText('settings.quota.title')).not.toBeInTheDocument();
    });
  });

  describe('when the instance disables public triggers', () => {
    beforeEach(() => {
      mocks.publicTriggersEnabled = false;
    });

    it('offers the visibility selector when enabled', () => {
      mocks.publicTriggersEnabled = true;

      render(<TriggerSettingsTab trigger={trigger} canManageAccess />);

      expect(screen.getByRole('radiogroup', { name: 'settings.visibility.title' })).toBeInTheDocument();
    });

    it('hides the visibility selector, the public events toggle and the quota', () => {
      mocks.allowPublicEvents = true;

      render(<TriggerSettingsTab trigger={trigger} canManageAccess />);

      expect(screen.queryByRole('radiogroup', { name: 'settings.visibility.title' })).not.toBeInTheDocument();
      expect(screen.queryByText('settings.visibility.allowPublicEvents')).not.toBeInTheDocument();
      expect(screen.queryByText('settings.quota.title')).not.toBeInTheDocument();
    });

    it('says nothing for a private trigger', () => {
      render(<TriggerSettingsTab trigger={trigger} canManageAccess />);

      expect(screen.queryByText('settings.visibility.disabledPublicNote')).not.toBeInTheDocument();
    });

    it('notes that a trigger public in the database is inert', () => {
      render(<TriggerSettingsTab trigger={{ ...trigger, visibility: 'public' }} canManageAccess />);

      expect(screen.getByText('settings.visibility.disabledPublicNote')).toBeInTheDocument();
    });

    it('lets the owner of a legacy public trigger make it private, never public', () => {
      mocks.isPublic = true;
      render(<TriggerSettingsTab trigger={{ ...trigger, visibility: 'public' }} canManageAccess />);

      expect(screen.queryByRole('radiogroup', { name: 'settings.visibility.title' })).not.toBeInTheDocument();
      expect(screen.queryByText('settings.visibility.levels.public')).not.toBeInTheDocument();
      fireEvent.click(screen.getByRole('button', { name: 'settings.visibility.makePrivate' }));

      expect(mocks.setIsPublic).toHaveBeenCalledTimes(1);
      expect(mocks.setIsPublic).toHaveBeenCalledWith(false);
    });

    it('confirms the pending switch to private once chosen', () => {
      mocks.isPublic = false;
      render(<TriggerSettingsTab trigger={{ ...trigger, visibility: 'public' }} canManageAccess />);

      expect(screen.queryByRole('button', { name: 'settings.visibility.makePrivate' })).not.toBeInTheDocument();
      expect(screen.getByText('settings.visibility.makePrivateDone')).toBeInTheDocument();
    });
  });
});
