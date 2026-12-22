import { render, screen } from '@testing-library/react';
import React from 'react';
import '@/shared/i18n';
import { Trigger } from '@/domain/entities/Trigger';
import { TriggerOwnerBadge } from '../TriggerOwnerBadge';

const mocks = vi.hoisted(() => ({
  tenants: [] as { id: string; name: string }[],
  isLoading: false,
}));

vi.mock('@/presentation/hooks/useTenants', () => ({
  useTenants: () => ({ data: mocks.tenants, isLoading: mocks.isLoading }),
}));

const makeTrigger = (
  overrides: Partial<Pick<Trigger, 'ownerType' | 'ownerId' | 'accountId'>>,
): Pick<Trigger, 'ownerType' | 'ownerId' | 'accountId'> => ({
  accountId: 'acc-1234-5678',
  ...overrides,
});

describe('TriggerOwnerBadge', () => {
  beforeEach(() => {
    mocks.tenants = [];
    mocks.isLoading = false;
  });

  it('labels account-owned triggers with a short id', () => {
    render(<TriggerOwnerBadge trigger={makeTrigger({ ownerType: 'account' })} />);

    expect(screen.getByText('Account · acc-1234')).toBeInTheDocument();
    expect(screen.getByRole('img', { name: 'Owned by account acc-1234-5678' })).toBeInTheDocument();
  });

  it('defaults a missing ownerType to account', () => {
    render(<TriggerOwnerBadge trigger={makeTrigger({})} />);

    expect(screen.getByText('Account · acc-1234')).toBeInTheDocument();
    expect(screen.getByTitle('acc-1234-5678')).toBeInTheDocument();
  });

  it('falls back to accountId when ownerId is missing', () => {
    render(<TriggerOwnerBadge trigger={makeTrigger({ accountId: 'acc-7777-1111' })} />);

    expect(screen.getByText('Account · acc-7777')).toBeInTheDocument();
    expect(screen.getByTitle('acc-7777-1111')).toBeInTheDocument();
  });

  it('resolves the tenant name for tenant-owned triggers', () => {
    mocks.tenants = [{ id: 'tenant-1', name: 'Acme' }];
    render(
      <TriggerOwnerBadge trigger={makeTrigger({ ownerType: 'tenant', ownerId: 'tenant-1' })} />,
    );

    expect(screen.getByText('Organization · Acme')).toBeInTheDocument();
    expect(screen.getByRole('img', { name: 'Owned by organization Acme' })).toBeInTheDocument();
  });

  it('falls back to the tenant id once the list is loaded', () => {
    render(
      <TriggerOwnerBadge trigger={makeTrigger({ ownerType: 'tenant', ownerId: 'tenant-9' })} />,
    );

    expect(screen.getByText('Organization · tenant-9')).toBeInTheDocument();
  });

  it('shows the type alone while the tenants list loads', () => {
    mocks.isLoading = true;
    render(
      <TriggerOwnerBadge trigger={makeTrigger({ ownerType: 'tenant', ownerId: 'tenant-9' })} />,
    );

    expect(screen.getByText('Organization')).toBeInTheDocument();
    expect(screen.queryByText('Organization · tenant-9')).not.toBeInTheDocument();
  });

  it('labels system-owned triggers', () => {
    render(<TriggerOwnerBadge trigger={makeTrigger({ ownerType: 'system', ownerId: 'system' })} />);

    expect(screen.getByText('System')).toBeInTheDocument();
    expect(screen.getByRole('img', { name: 'Owned by the system' })).toBeInTheDocument();
  });

  // A caller who reads a trigger only because it is public gets no owner id.
  it('renders nothing for an account owner without an id', () => {
    const { container } = render(
      <TriggerOwnerBadge trigger={{ ownerType: 'account' }} />,
    );

    expect(container).toBeEmptyDOMElement();
  });

  it('shows the type alone for an organization without an id', () => {
    render(<TriggerOwnerBadge trigger={{ ownerType: 'tenant' }} />);

    expect(screen.getByRole('img', { name: 'Organization' })).toBeInTheDocument();
  });
});
