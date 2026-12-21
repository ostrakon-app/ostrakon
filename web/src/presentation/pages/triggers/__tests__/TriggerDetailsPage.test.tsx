import { fireEvent, render, screen } from '@testing-library/react';
import React from 'react';
import { SSEConnectionState } from '@/domain/entities/SSEEvent';
import type { TriggerWithStats } from '@/domain/entities/Trigger';
import { TriggerDetailsPage } from '../TriggerDetailsPage';

const mocks = vi.hoisted(() => ({
  fire: vi.fn(),
  search: new URLSearchParams(),
  hasManagePermission: false,
  publicTriggersEnabled: true,
  trigger: {
    id: 'trigger-1',
    name: 'Deploys',
    slug: 'deploys',
    color: null,
    tags: [],
    accountId: 'acc-1',
    ownerType: 'tenant',
    ownerId: 'tenant-1',
    createdAt: '2026-01-01T00:00:00Z',
    allowPublicEvents: false,
    eventMode: 'click',
    maxBatchSize: null,
    totalEvents: 42,
    groupId: 'group-1',
    count: 7,
    trend: [],
    buckets: [],
    totalTriggers: '1',
    colorClass: '',
    bgClass: '',
    strokeColor: '',
    icon: '',
  } as TriggerWithStats,
}));

vi.mock('react-i18next', () => ({
  useTranslation: () => ({ t: (key: string) => key }),
}));

vi.mock('react-router-dom', () => ({
  useParams: () => ({ id: 'trigger-1' }),
  useSearchParams: () => [mocks.search, vi.fn()],
  Link: ({ to, children }: { to: string; children: React.ReactNode }) => (
    <a href={to}>{children}</a>
  ),
}));

vi.mock('@/presentation/hooks/usePermissions', () => ({
  useHasManagePermission: () => ({ hasManagePermission: mocks.hasManagePermission }),
}));

vi.mock('@/shared/utils/dateFormatter', () => ({
  useDateFormatter: () => ({ format: (value: unknown) => String(value) }),
}));

vi.mock('@/presentation/hooks/useGroups', () => ({
  useGroups: () => ({ data: [{ id: 'group-1', name: 'Ops' }] }),
}));

vi.mock('@/presentation/hooks/useTenants', () => ({
  useTenants: () => ({ data: [{ id: 'tenant-1', name: 'Acme' }] }),
}));

vi.mock('@/presentation/hooks/useSSE', () => ({
  useSSETriggerEvents: () => ({ connectionState: SSEConnectionState.DISCONNECTED }),
}));

vi.mock('@/presentation/hooks/useBatchedTriggerEvent', () => ({
  useBatchedTriggerEvent: () => ({ trigger: mocks.fire, isSending: false }),
}));

vi.mock('@/presentation/hooks/useMetadataSchema', () => ({
  useMetadataSchema: () => ({ data: undefined, isLoading: false }),
}));

vi.mock('@/presentation/hooks/useTriggerEvents', () => ({
  useTriggerEvents: () => ({
    data: undefined,
    isLoading: false,
    isFetchingNextPage: false,
    hasNextPage: false,
    fetchNextPage: vi.fn(),
  }),
}));

vi.mock('@/presentation/components/ui/LiveStatusBubble', () => ({
  LiveStatusBubble: () => <div data-testid="live-bubble" />,
}));

vi.mock('../TriggerOverviewTab', () => ({ TriggerOverviewTab: () => <div /> }));
vi.mock('../TriggerEventsTab', () => ({ TriggerEventsTab: () => <div /> }));
vi.mock('../TriggerExploreTab', () => ({
  TriggerExploreTab: ({ canMakePublic }: { canMakePublic?: boolean }) => (
    <div data-testid="explore-tab" data-can-make-public={String(canMakePublic)} />
  ),
}));
vi.mock('@/presentation/hooks/usePublicTriggersEnabled', () => ({
  usePublicTriggersEnabled: () => ({
    publicTriggersEnabled: mocks.publicTriggersEnabled,
    ready: true,
  }),
}));
vi.mock('../TriggerIntegrateTab', () => ({ TriggerIntegrateTab: () => <div /> }));
vi.mock('../TriggerSettingsTab', () => ({ TriggerSettingsTab: () => <div /> }));

vi.mock('@/presentation/viewModels/useTriggerDetailsViewModel', () => ({
  useTriggerDetailsViewModel: () => ({
    trigger: mocks.trigger,
    controls: {
      timeRange: '24h',
      setTimeRange: vi.fn(),
      customRange: null,
      setCustomRange: vi.fn(),
      interval: '1h',
      setInterval: vi.fn(),
      chartType: 'bar',
      setChartType: vi.fn(),
      minInterval: '30m',
      intervalOptions: ['30m', '1h', '6h'],
      queryParams: { from: 'now-24h', interval: '1h' },
    },
    isLoading: false,
    totalCount: 7,
    formatBucket: (bucket: string) => bucket,
  }),
}));

describe('TriggerDetailsPage header', () => {
  it('renders the tenant pill linking to the organization', () => {
    render(<TriggerDetailsPage />);

    expect(screen.getByText('header.tenant').closest('a')).toHaveAttribute(
      'href',
      '/orgs/tenant-1',
    );
  });

  it('renders group and mode as one muted line', () => {
    render(<TriggerDetailsPage />);

    expect(screen.getByText('header.context')).toBeInTheDocument();
  });

  it('renders Fire, x5 and x10, disabling the unsupported ones', () => {
    render(<TriggerDetailsPage />);

    expect(screen.getByRole('button', { name: 'header.fire' })).toBeEnabled();
    const batchButtons = screen.getAllByRole('button', { name: 'header.fireTimes' });
    expect(batchButtons).toHaveLength(2);
    batchButtons.forEach((button) => expect(button).toBeDisabled());
  });

  it('explains why the batch buttons are disabled in click mode', () => {
    render(<TriggerDetailsPage />);

    expect(screen.getByText('header.clickOnlyHint')).toBeInTheDocument();
    screen
      .getAllByRole('button', { name: 'header.fireTimes' })
      .forEach((button) => expect(button).toHaveAttribute('title', 'header.clickOnlyHint'));
  });

  it('flashes the total on fire', () => {
    render(<TriggerDetailsPage />);

    const total = screen.getByText('42');
    expect(total).toHaveClass('text-primary-text');

    fireEvent.click(screen.getByRole('button', { name: 'header.fire' }));

    expect(total).toHaveClass('text-success');
  });

  it('drops the floating live status bubble', () => {
    render(<TriggerDetailsPage />);

    expect(screen.queryByTestId('live-bubble')).not.toBeInTheDocument();
  });

  it('forwards the trigger max batch size to the batch hook', () => {
    const originalMode = mocks.trigger.eventMode;
    const originalMaxBatchSize = mocks.trigger.maxBatchSize;
    mocks.trigger.eventMode = 'both';
    mocks.trigger.maxBatchSize = 5;

    try {
      mocks.fire.mockClear();
      render(<TriggerDetailsPage />);

      // ×5 is the first "fireTimes" button.
      fireEvent.click(screen.getAllByRole('button', { name: 'header.fireTimes' })[0]);

      expect(mocks.fire).toHaveBeenCalledTimes(5);
      expect(mocks.fire).toHaveBeenCalledWith('trigger-1', undefined, 'both', 5);
    } finally {
      mocks.trigger.eventMode = originalMode;
      mocks.trigger.maxBatchSize = originalMaxBatchSize;
    }
  });
});

describe('TriggerDetailsPage explore tab', () => {
  const canMakePublic = (options: {
    visibility: 'public' | 'private';
    manage: boolean;
    enabled?: boolean;
  }) => {
    mocks.search = new URLSearchParams('tab=explore');
    mocks.trigger.visibility = options.visibility;
    mocks.hasManagePermission = options.manage;
    mocks.publicTriggersEnabled = options.enabled ?? true;
    render(<TriggerDetailsPage />);
    return screen.getByTestId('explore-tab').getAttribute('data-can-make-public');
  };

  afterEach(() => {
    mocks.search = new URLSearchParams();
    mocks.trigger.visibility = undefined;
    mocks.hasManagePermission = false;
    mocks.publicTriggersEnabled = true;
  });

  it('lets a manager of a public trigger publish panes', () => {
    expect(canMakePublic({ visibility: 'public', manage: true })).toBe('true');
  });

  it('does not offer it on a private trigger', () => {
    expect(canMakePublic({ visibility: 'private', manage: true })).toBe('false');
  });

  it('does not offer it without the manage right', () => {
    expect(canMakePublic({ visibility: 'public', manage: false })).toBe('false');
  });

  it('does not offer it when public triggers are disabled on the instance', () => {
    expect(canMakePublic({ visibility: 'public', manage: true, enabled: false })).toBe('false');
  });
});
