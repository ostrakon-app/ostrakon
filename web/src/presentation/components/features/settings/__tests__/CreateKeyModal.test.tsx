import { fireEvent, render, screen } from '@testing-library/react';
import React from 'react';
import '@/shared/i18n';
import { CreateKeyModal } from '../CreateKeyModal';

vi.mock('@/presentation/hooks/useApiKeys', () => ({
  useCreateApiKey: () => ({ mutate: vi.fn(), isPending: false }),
}));
vi.mock('@/presentation/hooks/useTenants', () => ({ useTenants: () => ({ data: [] }) }));
vi.mock('@/presentation/hooks/useTriggers', () => ({
  useTriggers: () => ({ data: [], isLoading: false }),
}));

describe('CreateKeyModal', () => {
  it('offers a create permission for triggers', () => {
    render(<CreateKeyModal open onOpenChange={() => undefined} />);

    expect(screen.getByRole('checkbox', { name: /Create/ })).toBeInTheDocument();
  });

  it('applies the plugin preset: create, hit and read on all triggers', () => {
    render(<CreateKeyModal open onOpenChange={() => undefined} />);

    fireEvent.click(screen.getByRole('button', { name: 'Specific trigger' }));
    fireEvent.click(screen.getByRole('button', { name: 'Plugin / telemetry' }));

    expect(screen.getByRole('button', { name: 'All triggers' })).toBeInTheDocument();
    ['trigger:create:*', 'trigger:hit:*', 'trigger:read:*'].forEach((scope) => {
      expect(screen.getAllByText(scope).length).toBeGreaterThan(0);
    });
  });
});
