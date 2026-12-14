import { render, screen } from '@testing-library/react';
import { MemoryRouter } from 'react-router-dom';
import '@/shared/i18n';
import { VersionBadge } from '../VersionBadge';

const mocks = vi.hoisted(() => ({
  useSystemInfo: vi.fn(),
  web: { version: 'v0.6.1', commit: 'aaaaaaa1111111', buildDate: 'x' },
}));

vi.mock('@/presentation/hooks/useSystemInfo', () => ({ useSystemInfo: mocks.useSystemInfo }));
vi.mock('@/shared/buildInfo', () => ({ WEB_BUILD: mocks.web }));

const renderBadge = () =>
  render(
    <MemoryRouter>
      <VersionBadge />
    </MemoryRouter>,
  );

describe('VersionBadge', () => {
  beforeEach(() => {
    mocks.web.version = 'v0.6.1';
    mocks.useSystemInfo.mockReturnValue({ data: undefined });
  });

  it('renders the local version at once and links to Settings > About', () => {
    renderBadge();
    const link = screen.getByRole('link', { name: 'v0.6.1' });
    expect(link).toHaveAttribute('href', '/settings/about');
    expect(link).not.toHaveAttribute('data-mismatch');
  });

  it('uses the warning state when API and web commits differ', () => {
    mocks.useSystemInfo.mockReturnValue({ data: { commit: 'bbbbbbb2222222' } });
    renderBadge();
    const link = screen.getByRole('link', { name: 'v0.6.1' });
    expect(link).toHaveAttribute('data-mismatch', 'true');
    expect(link).toHaveClass('text-warning');
  });

  it('uses the warning state on a version difference when the API sends no commit', () => {
    mocks.useSystemInfo.mockReturnValue({
      data: { version: 'v0.6.2', edition: 'saas', plansEnabled: true },
    });
    renderBadge();
    expect(screen.getByRole('link')).toHaveAttribute('data-mismatch', 'true');
  });

  it('stays muted on equal versions when the API sends no commit', () => {
    mocks.useSystemInfo.mockReturnValue({
      data: { version: 'v0.6.1', edition: 'saas', plansEnabled: true },
    });
    renderBadge();
    expect(screen.getByRole('link')).not.toHaveAttribute('data-mismatch');
  });

  it('stays muted when commits match', () => {
    mocks.useSystemInfo.mockReturnValue({ data: { commit: 'aaaaaaa1111111' } });
    renderBadge();
    expect(screen.getByRole('link')).toHaveClass('text-text-secondary');
  });

  it('shows dev builds as "dev · short commit"', () => {
    mocks.web.version = 'dev';
    renderBadge();
    expect(screen.getByRole('link', { name: 'dev · aaaaaaa' })).toBeInTheDocument();
  });
});
