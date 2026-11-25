import { fireEvent, render, screen } from '@testing-library/react';
import React from 'react';
import type { TriggerWithStats } from '@/domain/entities/Trigger';
import { TriggerIntegrateTab } from '../TriggerIntegrateTab';

const mocks = vi.hoisted(() => ({
  tenants: [] as { id: string; name: string }[],
}));

vi.mock('@/presentation/hooks/useTenants', () => ({
  useTenants: () => ({ data: mocks.tenants, isLoading: false }),
}));

vi.mock('react-i18next', () => ({
  useTranslation: () => ({
    t: (key: string, options?: Record<string, unknown>) =>
      options ? `${key}|${JSON.stringify(options)}` : key,
  }),
}));

const trigger: TriggerWithStats = {
  id: 'trigger-1',
  name: 'Deploys',
  slug: 'deploys',
  color: null,
  tags: ['public'],
  accountId: 'acc-1',
  createdAt: '2026-01-01T00:00:00Z',
  allowPublicEvents: true,
  eventMode: 'both',
  maxBatchSize: 100,
  totalEvents: 42,
  groupId: null,
  count: 7,
  trend: [],
  buckets: [],
  totalTriggers: '1',
  colorClass: '',
  bgClass: '',
  strokeColor: '',
  icon: '',
};

const promptText = (container: HTMLElement): string => {
  const blocks = container.querySelectorAll('pre');
  return blocks[blocks.length - 1]?.textContent ?? '';
};

describe('TriggerIntegrateTab', () => {
  beforeEach(() => {
    mocks.tenants = [];
  });

  it('reads the visibility field in the identifiers, not the public tag', () => {
    const { rerender } = render(
      <TriggerIntegrateTab trigger={{ ...trigger, tags: ['public'], visibility: 'private' }} />,
    );
    expect(screen.getByText('integrate.identifiers.private')).toBeInTheDocument();

    rerender(<TriggerIntegrateTab trigger={{ ...trigger, tags: [], visibility: 'public' }} />);
    expect(screen.getByText('integrate.identifiers.public')).toBeInTheDocument();
  });

  it('shows the owner organization next to a private level', () => {
    mocks.tenants = [{ id: 'org-1', name: 'Acme' }];
    render(
      <TriggerIntegrateTab
        trigger={{ ...trigger, tags: [], visibility: 'private', ownerType: 'tenant', ownerId: 'org-1' }}
      />,
    );

    expect(
      screen.getByText('integrate.identifiers.privateOrg|{"name":"Acme"}'),
    ).toBeInTheDocument();
  });

  it('switches use cases through the chip row', () => {
    const { container } = render(<TriggerIntegrateTab trigger={trigger} />);

    fireEvent.click(screen.getByRole('button', { name: 'integrate.ai.cases.ci.label' }));

    expect(promptText(container)).toContain('integrate.ai.cases.ci.task');
  });

  it('toggles the metadata keys attached to the prompt', () => {
    const { container } = render(<TriggerIntegrateTab trigger={trigger} />);

    expect(promptText(container)).toContain('duration_ms');

    fireEvent.click(screen.getByRole('button', { name: 'duration_ms' }));

    expect(promptText(container)).not.toContain('duration_ms');
  });
});

describe('snippet and prompt API key variable', () => {
  it('names the key variable OSTRAKON_API_KEY in the snippets', () => {
    const { container } = render(<TriggerIntegrateTab trigger={trigger} />);
    const text = container.textContent ?? '';

    expect(text).toContain('$OSTRAKON_API_KEY');
    expect(text).not.toContain('BC_KEY');
  });

  it.each(['en', 'fr'])('uses OSTRAKON_API_KEY in the %s prompt template', async (lng) => {
    const locale = (await import(`@/shared/i18n/locales/${lng}/triggers.json`)).default;
    const template: string = locale.integrate.ai.promptTemplate;

    expect(template).toContain('OSTRAKON_API_KEY');
    expect(template).not.toContain('BC_KEY');
  });
});
