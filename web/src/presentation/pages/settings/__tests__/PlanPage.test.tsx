import { render, screen } from '@testing-library/react';
import React from 'react';
import '@/shared/i18n';
import { useAuthStore } from '@/presentation/stores/authStore';
import { PlanPage } from '../PlanPage';

vi.mock('@/presentation/hooks/useTriggers', () => ({
  useTriggers: () => ({ data: [{ id: 'trigger-1' }, { id: 'trigger-2' }] }),
}));

describe('PlanPage', () => {
  beforeEach(() => {
    useAuthStore.setState({
      account: {
        id: 'account-1',
        plan: 'premium',
        limits: { maxTriggers: 100, rpm: 12000, retention: '1 year', isUnlimited: false },
        createdAt: '2026-01-01',
      },
    });
  });

  afterEach(() => {
    useAuthStore.setState({ account: null });
  });

  it('shows every plan tier with its price', () => {
    render(<PlanPage />);

    expect(screen.getByRole('heading', { name: 'Plan & usage' })).toBeInTheDocument();
    expect(screen.getByText('Free')).toBeInTheDocument();
    expect(screen.getAllByText('Premium').length).toBeGreaterThan(0);
    expect(screen.getByText('Enterprise')).toBeInTheDocument();
    expect(screen.getByText('Admin')).toBeInTheDocument();
    expect(screen.getByText('$0/mo')).toBeInTheDocument();
    expect(screen.getAllByText('$29/mo').length).toBeGreaterThan(0);
    expect(screen.getAllByText('On request')).toHaveLength(2);
  });

  it('shows the real API limits and represents unlimited tiers', () => {
    render(<PlanPage />);

    expect(screen.getByText('2 / 100')).toBeInTheDocument();
    expect(screen.getByText('600 rpm')).toBeInTheDocument();
    expect(screen.getAllByText('1 year').length).toBeGreaterThan(0);
    expect(screen.getByText('10 years')).toBeInTheDocument();
    expect(screen.getAllByText('Organizations').length).toBeGreaterThan(0);
    expect(screen.getAllByText('Unlimited').length).toBeGreaterThan(0);
  });

  it('renders a current-plan CTA and a support link per other plan card', () => {
    render(<PlanPage />);

    const currentCtas = screen.getAllByRole('button', { name: 'Current plan' });
    expect(currentCtas).toHaveLength(1);
    expect(currentCtas[0]).toBeDisabled();

    const contactLinks = screen.getAllByRole('link', { name: 'Contact support' });
    expect(contactLinks).toHaveLength(3);
    contactLinks.forEach((link) => {
      expect(link).toHaveAttribute('href', 'mailto:support@becounted.io');
    });
  });
});
