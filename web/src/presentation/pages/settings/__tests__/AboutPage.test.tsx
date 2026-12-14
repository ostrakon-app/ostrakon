import { fireEvent, render, screen, waitFor } from '@testing-library/react';
import { MemoryRouter } from 'react-router-dom';
import '@/shared/i18n';
import type { SystemInfo } from '@/domain/entities/SystemInfo';
import { AboutPage } from '../AboutPage';

const mocks = vi.hoisted(() => ({
  useSystemInfo: vi.fn(),
  refetch: vi.fn(),
  toastSuccess: vi.fn(),
  web: { version: 'v0.6.1', commit: 'aaaaaaa1111111', buildDate: '2026-11-18T09:00:00Z' },
}));

vi.mock('@/presentation/hooks/useSystemInfo', () => ({ useSystemInfo: mocks.useSystemInfo }));
vi.mock('@/shared/buildInfo', () => ({ WEB_BUILD: mocks.web }));
vi.mock('@/presentation/components/ui', async (importOriginal) => ({
  ...(await importOriginal<typeof import('@/presentation/components/ui')>()),
  toastSuccess: mocks.toastSuccess,
}));

const apiInfo: SystemInfo = {
  version: 'v0.6.1',
  commit: 'aaaaaaa1111111',
  buildDate: '2026-11-18T10:00:00Z',
  environment: 'prod',
  edition: 'saas',
  plansEnabled: true,
  migration: { applied: 13, expected: 13, dirty: false },
  timescaledbVersion: '2.24.0',
};

const renderPage = (info?: Partial<SystemInfo>) => {
  mocks.useSystemInfo.mockReturnValue({
    data: info ? { ...apiInfo, ...info } : undefined,
    isError: !info,
    refetch: mocks.refetch,
  });
  return render(
    <MemoryRouter>
      <AboutPage />
    </MemoryRouter>,
  );
};

describe('AboutPage', () => {
  beforeEach(() => vi.clearAllMocks());

  it('shows web and API blocks with the short commit', () => {
    renderPage({ commit: 'bbbbbbb2222222' });
    expect(screen.getByText('aaaaaaa')).toBeInTheDocument();
    expect(screen.getByText('bbbbbbb')).toBeInTheDocument();
    expect(screen.getByText('prod')).toBeInTheDocument();
    expect(screen.getByText('2.24.0')).toBeInTheDocument();
  });

  it('hides the admin-only rows and the warnings when the API sends the reduced payload', () => {
    mocks.useSystemInfo.mockReturnValue({
      data: { version: 'v0.6.1', edition: 'saas', plansEnabled: true },
      isError: false,
      refetch: mocks.refetch,
    });
    render(
      <MemoryRouter>
        <AboutPage />
      </MemoryRouter>,
    );

    expect(screen.getAllByText('v0.6.1')).toHaveLength(2);
    // Only the web block keeps its commit, build date rows
    expect(screen.getAllByText('Commit')).toHaveLength(1);
    expect(screen.getAllByText('Build date')).toHaveLength(1);
    expect(screen.queryByText('Environment')).not.toBeInTheDocument();
    expect(screen.queryByText('Migrations')).not.toBeInTheDocument();
    expect(screen.queryByText('TimescaleDB')).not.toBeInTheDocument();
    expect(screen.queryByRole('alert')).not.toBeInTheDocument();
  });

  it('shows the mismatch banner with versions when a non-admin API version differs', () => {
    mocks.useSystemInfo.mockReturnValue({
      data: { version: 'v0.6.2', edition: 'saas', plansEnabled: true },
      isError: false,
      refetch: mocks.refetch,
    });
    render(
      <MemoryRouter>
        <AboutPage />
      </MemoryRouter>,
    );
    expect(screen.getByText('This tab runs a different build than the server')).toBeInTheDocument();
    expect(screen.getByText(/web app \(v0\.6\.1\) and the API \(v0\.6\.2\)/)).toBeInTheDocument();
  });

  it('refetches the system info when the page mounts', () => {
    renderPage();
    expect(mocks.refetch).toHaveBeenCalledTimes(1);
  });

  it('hides the mismatch banner when commits match', () => {
    renderPage();
    expect(
      screen.queryByText('This tab runs a different build than the server'),
    ).not.toBeInTheDocument();
  });

  it('shows the mismatch banner with a reload button when commits differ', () => {
    const reload = vi.fn();
    vi.stubGlobal('location', { ...window.location, reload });
    renderPage({ commit: 'bbbbbbb2222222' });

    expect(screen.getByText('This tab runs a different build than the server')).toBeInTheDocument();
    fireEvent.click(screen.getByRole('button', { name: 'Reload' }));
    expect(reload).toHaveBeenCalled();
    vi.unstubAllGlobals();
  });

  it('warns when migrations are behind or dirty', () => {
    renderPage({ migration: { applied: 12, expected: 13, dirty: false } });
    expect(
      screen.getByText('The database schema does not match this server version.'),
    ).toBeInTheDocument();
  });

  it('warns on a dirty migration', () => {
    renderPage({ migration: { applied: 13, expected: 13, dirty: true } });
    expect(
      screen.getByText('The last migration did not finish. Check the API logs.'),
    ).toBeInTheDocument();
  });

  it('does not warn when migrations are in sync', () => {
    renderPage();
    expect(screen.queryByRole('alert')).not.toBeInTheDocument();
  });

  it('hides TimescaleDB when empty', () => {
    renderPage({ timescaledbVersion: '' });
    expect(screen.queryByText('TimescaleDB')).not.toBeInTheDocument();
  });

  it('links the release changelog for tagged versions only', () => {
    const { unmount } = renderPage();
    expect(screen.getByRole('link', { name: /Changelog/ })).toHaveAttribute(
      'href',
      'https://github.com/ostrakon-app/ostrakon/releases/tag/v0.6.1',
    );
    unmount();
    mocks.web.version = 'main-abc1234';
    renderPage();
    expect(screen.queryByRole('link', { name: /Changelog/ })).not.toBeInTheDocument();
    mocks.web.version = 'v0.6.1';
  });

  it('shows the CLI install command, the releases link and the guide link', () => {
    renderPage();
    expect(screen.getByRole('heading', { name: 'CLI' })).toBeInTheDocument();
    expect(screen.getByText('curl -fsSL https://ostrakon.dev/install.sh | sh')).toBeInTheDocument();
    expect(screen.getByRole('link', { name: /CLI releases/ })).toHaveAttribute(
      'href',
      'https://github.com/ostrakon-app/ostra/releases',
    );
    const guideLink = screen.getByRole('link', { name: /CLI guide/ });
    expect(guideLink).toHaveAttribute('href', 'https://docs.ostrakon.dev/guides/cli/');
    expect(guideLink).toHaveAttribute('target', '_blank');
    expect(guideLink).toHaveAttribute('rel', 'noopener noreferrer');
  });

  it('never points at this site for the CLI download', () => {
    renderPage();
    const hrefs = screen.getAllByRole('link').map((link) => link.getAttribute('href') ?? '');
    expect(hrefs.some((href) => href.includes('/bctl'))).toBe(false);
    expect(
      screen.queryByText(new RegExp(`${window.location.origin}/install.sh`)),
    ).not.toBeInTheDocument();
  });

  it('copies the install command and confirms with a toast', async () => {
    const writeText = vi.fn().mockResolvedValue(undefined);
    Object.defineProperty(navigator, 'clipboard', { value: { writeText }, configurable: true });
    renderPage();

    fireEvent.click(screen.getByRole('button', { name: 'Copy install command' }));

    await waitFor(() => expect(mocks.toastSuccess).toHaveBeenCalledWith('Install command copied'));
    expect(writeText).toHaveBeenCalledWith('curl -fsSL https://ostrakon.dev/install.sh | sh');
  });

  it('copies the info as plain text and confirms with a toast', async () => {
    const writeText = vi.fn().mockResolvedValue(undefined);
    Object.defineProperty(navigator, 'clipboard', { value: { writeText }, configurable: true });
    renderPage({ commit: 'aaaaaaa1111111' });

    fireEvent.click(screen.getByRole('button', { name: 'Copy' }));

    await waitFor(() => expect(mocks.toastSuccess).toHaveBeenCalledWith('Version info copied'));
    const text = writeText.mock.calls[0][0] as string;
    expect(text).toContain('version: v0.6.1');
    expect(text).toContain('environment: prod');
    expect(text).toContain('migration: 13/13');
  });
});
