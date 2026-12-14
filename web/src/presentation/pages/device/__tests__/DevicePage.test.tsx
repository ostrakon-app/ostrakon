import { fireEvent, render, screen, waitFor } from '@testing-library/react';
import { MemoryRouter, Route, Routes } from 'react-router-dom';
import '@/shared/i18n';
import { useAuthStore } from '@/presentation/stores/authStore';
import { DEVICE_PENDING_KEY, saveDevicePending } from '@/shared/utils/devicePending';
import { DevicePage } from '../DevicePage';

const { lookup, approve, deny } = vi.hoisted(() => ({ lookup: vi.fn(), approve: vi.fn(), deny: vi.fn() }));

vi.mock('@/infrastructure/api/deviceApi', () => ({ deviceApi: { lookup, approve, deny } }));

const request = {
  client: 'ostra CLI',
  ip: '203.0.113.7',
  userAgent: 'ostra/0.9.0 (Linux; amd64)',
  createdAt: new Date(Date.now() - 3 * 60 * 1000).toISOString(),
  expiresAt: new Date(Date.now() + 7 * 60 * 1000).toISOString(),
  viewerIp: '198.51.100.2',
};

const apiError = (status: number, error: string) =>
  Object.assign(new Error(error), { status, data: { error } });

const renderPage = (url = '/device?code=WDJB-MJHT') =>
  render(
    <MemoryRouter initialEntries={[url]}>
      <Routes>
        <Route path="/device" element={<DevicePage />} />
        <Route path="/auth/login" element={<p data-testid="login" />} />
        <Route path="/auth/register" element={<p data-testid="register" />} />
        <Route path="/" element={<p data-testid="home" />} />
      </Routes>
    </MemoryRouter>,
  );

const signIn = (signedIn: boolean) =>
  useAuthStore.setState({
    accessToken: signedIn ? 'jwt' : null,
    tokenExpiry: signedIn ? Date.now() + 600_000 : null,
    _hasHydrated: true,
    isRefreshing: false,
  });

beforeEach(() => {
  vi.clearAllMocks();
  sessionStorage.clear();
  signIn(true);
});

describe('DevicePage signed in', () => {
  it('pre-fills the code from the link and never checks or approves by itself', () => {
    renderPage();
    expect(screen.getByLabelText('Code shown in your terminal')).toHaveValue('WDJB-MJHT');
    expect(lookup).not.toHaveBeenCalled();
    expect(approve).not.toHaveBeenCalled();
  });

  it('keeps the Check button off until the code is complete and normalises typing', () => {
    renderPage('/device');
    const input = screen.getByLabelText('Code shown in your terminal');
    const check = screen.getByRole('button', { name: 'Check' });
    expect(check).toBeDisabled();
    fireEvent.change(input, { target: { value: 'wdjb mjht' } });
    expect(input).toHaveValue('WDJB-MJHT');
    expect(check).toBeEnabled();
  });

  it('shows the request, the warning and both IPs after Check', async () => {
    lookup.mockResolvedValue(request);
    renderPage();
    fireEvent.click(screen.getByRole('button', { name: 'Check' }));

    expect(await screen.findByText('203.0.113.7')).toBeInTheDocument();
    expect(lookup).toHaveBeenCalledWith('WDJB-MJHT');
    expect(screen.getByText('198.51.100.2')).toBeInTheDocument();
    expect(screen.getByText('ostra CLI')).toBeInTheDocument();
    expect(screen.getByText('ostra CLI · Linux')).toBeInTheDocument();
    expect(screen.getByText('3 minutes ago')).toBeInTheDocument();
    expect(screen.getByRole('note')).toHaveTextContent('Only approve if you just ran ostra login yourself');
    expect(approve).not.toHaveBeenCalled();
  });

  it('approves and tells the user to go back to the terminal', async () => {
    lookup.mockResolvedValue(request);
    approve.mockResolvedValue(undefined);
    renderPage();
    fireEvent.click(screen.getByRole('button', { name: 'Check' }));
    fireEvent.click(await screen.findByRole('button', { name: 'Approve' }));

    expect(await screen.findByText('Done')).toBeInTheDocument();
    expect(screen.getByText(/Return to your terminal/)).toBeInTheDocument();
    expect(approve).toHaveBeenCalledWith('WDJB-MJHT');
    expect(deny).not.toHaveBeenCalled();
  });

  it('denies', async () => {
    lookup.mockResolvedValue(request);
    deny.mockResolvedValue(undefined);
    renderPage();
    fireEvent.click(screen.getByRole('button', { name: 'Check' }));
    fireEvent.click(await screen.findByRole('button', { name: 'Deny' }));

    expect(await screen.findByText('Request denied')).toBeInTheDocument();
    expect(deny).toHaveBeenCalledWith('WDJB-MJHT');
    expect(approve).not.toHaveBeenCalled();
  });

  it.each([
    [404, 'device_code_not_found', /unknown, expired or already used/],
    [429, 'rate_limited', /Too many attempts/],
    [503, 'service_unavailable', /Server unavailable/],
    [500, 'boom', /Something went wrong/],
  ])('shows the lookup failure %i %s', async (status, code, text) => {
    lookup.mockRejectedValue(apiError(status, code));
    renderPage();
    fireEvent.click(screen.getByRole('button', { name: 'Check' }));
    expect(await screen.findByRole('alert')).toHaveTextContent(text);
    expect(screen.queryByRole('button', { name: 'Approve' })).not.toBeInTheDocument();
  });

  it('shows the missing-session refusal on approve and stays on the card', async () => {
    lookup.mockResolvedValue(request);
    approve.mockRejectedValue(apiError(403, 'session_required'));
    renderPage();
    fireEvent.click(screen.getByRole('button', { name: 'Check' }));
    fireEvent.click(await screen.findByRole('button', { name: 'Approve' }));

    expect(await screen.findByRole('alert')).toHaveTextContent(/session could not be confirmed/);
    expect(screen.queryByText('Done')).not.toBeInTheDocument();
    expect(screen.getByRole('button', { name: 'Approve' })).toBeInTheDocument();
  });

  it('picks up a code kept across a login and clears it', async () => {
    saveDevicePending('BCDF-GHJK');
    renderPage('/device');
    expect(screen.getByLabelText('Code shown in your terminal')).toHaveValue('BCDF-GHJK');
    await waitFor(() => expect(sessionStorage.getItem(DEVICE_PENDING_KEY)).toBeNull());
  });
});

describe('DevicePage signed out', () => {
  beforeEach(() => signIn(false));

  it('keeps the code for after the login and offers to log in', async () => {
    renderPage();
    expect(screen.getByText('Sign in to continue')).toBeInTheDocument();
    await waitFor(() => expect(sessionStorage.getItem(DEVICE_PENDING_KEY)).toContain('WDJB-MJHT'));
    expect(lookup).not.toHaveBeenCalled();

    fireEvent.click(screen.getByRole('button', { name: 'Log in' }));
    expect(await screen.findByTestId('login')).toBeInTheDocument();
  });

  it('keeps nothing when the link has no valid code', () => {
    renderPage('/device?code=nope');
    expect(screen.getByText('Sign in to continue')).toBeInTheDocument();
    expect(sessionStorage.getItem(DEVICE_PENDING_KEY)).toBeNull();
  });

  it('waits for the session to settle before choosing', () => {
    useAuthStore.setState({ _hasHydrated: true, isRefreshing: true });
    renderPage();
    expect(screen.queryByText('Sign in to continue')).not.toBeInTheDocument();
    expect(screen.getByRole('status')).toBeInTheDocument();
  });
});
