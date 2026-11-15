import { fireEvent, render, screen } from '@testing-library/react';
import React from 'react';
import { MemoryRouter, Route, Routes } from 'react-router-dom';
import '@/shared/i18n';
import type { PublicTriggerWithStats } from '@/domain/entities/Trigger';
import { PublicTriggerCard } from '../PublicTriggerCard';

const mocks = vi.hoisted(() => ({
  mutateAsync: vi.fn(),
}));

vi.mock('@/presentation/hooks/usePublicTriggers', () => ({
  useCreatePublicEvent: () => ({ mutateAsync: mocks.mutateAsync, isPending: false }),
}));

vi.mock('sonner', () => ({ toast: { success: vi.fn(), error: vi.fn() } }));

const trigger: PublicTriggerWithStats = {
  id: 'open-1',
  name: 'Global Clicker',
  color: '#3b82f6',
  description: 'A global counter anyone can increment.',
  tags: ['analytics', 'public'],
  owner: 'Acme Corp',
  ownerType: 'tenant',
  allowPublicEvents: true,
  eventMode: 'both',
  maxBatchSize: null,
  totalEvents: 1234,
  count: 42,
  trend: [1, 2, 3],
  buckets: [],
  colorClass: 'text-blue-400',
  bgClass: 'bg-blue-500/20',
  strokeColor: '#60a5fa',
};

const renderCard = (overrides: Partial<PublicTriggerWithStats> = {}, showInRange = true) =>
  render(
    <MemoryRouter initialEntries={['/explore']}>
      <Routes>
        <Route
          path="/explore"
          element={
            <PublicTriggerCard
              trigger={{ ...trigger, ...overrides }}
              showInRange={showInRange}
            />
          }
        />
        <Route path="/explore/:id" element={<div data-testid="details-page" />} />
      </Routes>
    </MemoryRouter>
  );

describe('PublicTriggerCard', () => {
  beforeEach(() => {
    vi.clearAllMocks();
  });

  it('renders the name, description, tag pills, total, in-range count and owner', () => {
    renderCard();

    expect(screen.getByText('Global Clicker')).toBeInTheDocument();
    expect(screen.getByText('A global counter anyone can increment.')).toBeInTheDocument();
    expect(screen.getByText('#analytics')).toBeInTheDocument();
    expect(screen.getByText('#public')).toBeInTheDocument();
    expect(screen.getByText((1234).toLocaleString())).toBeInTheDocument();
    expect(screen.getByText(`42 · by Acme Corp`)).toBeInTheDocument();
    expect(screen.queryByText('All-Time Events')).not.toBeInTheDocument();
  });

  it('shows the open badge and both actions for an open trigger', () => {
    renderCard();

    expect(screen.getByText('Open')).toBeInTheDocument();
    expect(screen.getByRole('button', { name: /fire event/i })).toBeInTheDocument();
    expect(screen.getByRole('button', { name: /view details/i })).toBeInTheDocument();
  });

  it('shows the read-only badge and no fire action for a read-only trigger', () => {
    renderCard({ allowPublicEvents: false });

    expect(screen.getByText('Read-only')).toBeInTheDocument();
    expect(screen.queryByRole('button', { name: /fire event/i })).not.toBeInTheDocument();
    expect(screen.getByRole('button', { name: /view details/i })).toBeInTheDocument();
  });

  it('fires an event without navigating away', () => {
    renderCard();

    fireEvent.click(screen.getByRole('button', { name: /fire event/i }));

    expect(mocks.mutateAsync).toHaveBeenCalledWith({ triggerId: 'open-1' });
    expect(screen.queryByTestId('details-page')).not.toBeInTheDocument();
  });

  it('navigates to the details page from the title link', () => {
    renderCard();

    fireEvent.click(screen.getByRole('link', { name: 'Global Clicker' }));
    expect(screen.getByTestId('details-page')).toBeInTheDocument();
  });

  it('exposes the title as a real link so keyboard and middle-click work', () => {
    renderCard();

    expect(screen.getByRole('link', { name: 'Global Clicker' })).toHaveAttribute(
      'href',
      '/explore/open-1'
    );
    expect(screen.getByRole('group', { name: 'Global Clicker' })).toBeInTheDocument();
  });

  it('renders no tag row when the trigger has no tags', () => {
    renderCard({ tags: [] });

    expect(screen.queryByText('#analytics')).not.toBeInTheDocument();
    expect(screen.queryAllByText(/^#/)).toHaveLength(0);
  });

  it('hides the in-range count when the window has no lower bound', () => {
    renderCard({}, false);

    expect(screen.getByText('by Acme Corp')).toBeInTheDocument();
    expect(screen.queryByText(/42 · by/)).not.toBeInTheDocument();
  });
});
