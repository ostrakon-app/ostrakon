import { fireEvent, render, screen } from '@testing-library/react';
import React from 'react';
import '@/shared/i18n';
import type { TriggerWithStats } from '@/domain/entities/Trigger';
import type { DashboardTriggerRow } from '@/domain/models/dashboardModel';
import { WallTriggerCard } from '../WallTriggerCard';

const trigger: TriggerWithStats = {
  id: 't1',
  name: 'nas-cron',
  slug: null,
  color: null,
  tags: [],
  accountId: 'account-1',
  createdAt: '2026-01-01T00:00:00Z',
  allowPublicEvents: false,
  eventMode: 'both',
  maxBatchSize: null,
  totalEvents: 204,
  groupId: null,
  count: 12,
  trend: [1, 2, 1],
  buckets: [],
  totalTriggers: '12',
  colorClass: '',
  bgClass: '',
  strokeColor: '#60a5fa',
  icon: 'bolt',
};

const triggerRow: DashboardTriggerRow = {
  trigger,
  count24h: 12,
  trend12h: [1, 2, 1],
  lastEventAt: new Date(Date.now() - 29 * 60_000).toISOString(),
};

const renderCard = (overrides?: Partial<DashboardTriggerRow>) =>
  render(
    <WallTriggerCard
      triggerRow={{ ...triggerRow, ...overrides }}
      onFire={vi.fn()}
      onOpen={vi.fn()}
    />,
  );

describe('WallTriggerCard', () => {
  it('shows the 24h count as the big number and the total plus last event on the sub line', () => {
    renderCard();

    const bigNumber = screen.getByText('12');
    expect(bigNumber).toHaveClass('text-kpi-lg');
    expect(screen.getByText('204 total · 29m')).toBeInTheDocument();
  });

  it('shows a dash, never 0, when the trigger has no stats', () => {
    renderCard({ count24h: null, trigger: { ...trigger, statsUnavailable: true } });

    expect(screen.queryByText('0')).not.toBeInTheDocument();
    expect(screen.getAllByText('—').length).toBeGreaterThan(0);
  });

  it('renders the trigger colour dot', () => {
    const { container } = renderCard();

    expect(container.querySelector('span[aria-hidden="true"]')).toHaveStyle({
      backgroundColor: '#60a5fa',
    });
  });

  it('fires without opening the card', () => {
    const onFire = vi.fn();
    const onOpen = vi.fn();
    render(<WallTriggerCard triggerRow={triggerRow} onFire={onFire} onOpen={onOpen} />);

    fireEvent.click(screen.getByRole('button', { name: 'Fire an event for nas-cron' }));

    expect(onFire).toHaveBeenCalledWith(trigger);
    expect(onOpen).not.toHaveBeenCalled();
  });

  it('opens the trigger when the card is clicked', () => {
    const onOpen = vi.fn();
    render(<WallTriggerCard triggerRow={triggerRow} onFire={vi.fn()} onOpen={onOpen} />);

    fireEvent.click(screen.getByRole('button', { name: 'nas-cron' }));

    expect(onOpen).toHaveBeenCalledWith('t1');
  });
});
