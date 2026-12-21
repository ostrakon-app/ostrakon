import { render, screen } from '@testing-library/react';
import '@/shared/i18n';
import { PublicTriggersRoute } from '../PublicTriggersRoute';

const mocks = vi.hoisted(() => ({
  state: { publicTriggersEnabled: true, ready: true },
}));

vi.mock('@/presentation/hooks/usePublicTriggersEnabled', () => ({
  usePublicTriggersEnabled: () => mocks.state,
}));

const renderRoute = () =>
  render(
    <PublicTriggersRoute>
      <div>{'explore page'}</div>
    </PublicTriggersRoute>,
  );

describe('PublicTriggersRoute', () => {
  beforeEach(() => {
    mocks.state = { publicTriggersEnabled: true, ready: true };
  });

  it('renders the page when public triggers are enabled', () => {
    renderRoute();

    expect(screen.getByText('explore page')).toBeInTheDocument();
  });

  it('shows the disabled state instead of the page when the instance turns them off', () => {
    mocks.state = { publicTriggersEnabled: false, ready: true };

    renderRoute();

    expect(screen.queryByText('explore page')).not.toBeInTheDocument();
    expect(screen.getByText('Explore is disabled on this instance')).toBeInTheDocument();
  });

  it('mounts nothing until the answer is known, so no /public request is made', () => {
    mocks.state = { publicTriggersEnabled: true, ready: false };

    renderRoute();

    expect(screen.queryByText('explore page')).not.toBeInTheDocument();
    expect(screen.getByRole('status')).toBeInTheDocument();
  });
});
