import { fireEvent, render, screen, waitFor } from '@testing-library/react';
import { MemoryRouter, Route, Routes } from 'react-router-dom';
import '@/shared/i18n';
import { useAuthStore } from '@/presentation/stores/authStore';
import { DEVICE_PENDING_KEY, hasDevicePending, markDevicePending } from '@/shared/utils/devicePending';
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

const renderPage = (url = '/device') =>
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

// Pastes the code and presses Check.
const checkCode = async (code = 'wdjb mjht') => {
  renderPage();
  fireEvent.change(screen.getByLabelText('Paste the code shown in your terminal'), { target: { value: code } });
  fireEvent.click(screen.getByRole('button', { name: 'Check' }));
};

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
  it('never pre-fills from a ?code= in the URL, and focuses the input', () => {
    renderPage('/device?code=WDJB-MJHT');
    const input = screen.getByLabelText('Paste the code shown in your terminal');
    expect(input).toHaveValue('');
    expect(input).toHaveFocus();
    expect(screen.getByRole('button', { name: 'Check' })).toBeDisabled();
    expect(lookup).not.toHaveBeenCalled();
    expect(approve).not.toHaveBeenCalled();
  });

  it.each(['wdjbmjht', 'WDJB-MJHT', ' wdjb mjht ', 'wdjb-mjht\n'])('accepts the pasted code %j', (pasted) => {
    renderPage('/device');
    const input = screen.getByLabelText('Paste the code shown in your terminal');
    fireEvent.change(input, { target: { value: pasted } });
    expect(input).toHaveValue('WDJB-MJHT');
    expect(screen.getByRole('button', { name: 'Check' })).toBeEnabled();
  });

  it('keeps the Check button off until the code is complete and normalises typing', () => {
    renderPage('/device');
    const input = screen.getByLabelText('Paste the code shown in your terminal');
    const check = screen.getByRole('button', { name: 'Check' });
    expect(check).toBeDisabled();
    fireEvent.change(input, { target: { value: 'wdjb mjht' } });
    expect(input).toHaveValue('WDJB-MJHT');
    expect(check).toBeEnabled();
  });

  it('shows the request, the warning and both IPs after Check', async () => {
    lookup.mockResolvedValue(request);
    await checkCode();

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
    await checkCode();
    fireEvent.click(await screen.findByRole('button', { name: 'Approve' }));

    expect(await screen.findByText('Done')).toBeInTheDocument();
    expect(screen.getByText(/Return to your terminal/)).toBeInTheDocument();
    expect(approve).toHaveBeenCalledWith('WDJB-MJHT');
    expect(deny).not.toHaveBeenCalled();
  });

  it('denies', async () => {
    lookup.mockResolvedValue(request);
    deny.mockResolvedValue(undefined);
    await checkCode();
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
    await checkCode();
    expect(await screen.findByRole('alert')).toHaveTextContent(text);
    expect(screen.queryByRole('button', { name: 'Approve' })).not.toBeInTheDocument();
  });

  it('shows the missing-session refusal on approve and stays on the card', async () => {
    lookup.mockResolvedValue(request);
    approve.mockRejectedValue(apiError(403, 'session_required'));
    await checkCode();
    fireEvent.click(await screen.findByRole('button', { name: 'Approve' }));

    expect(await screen.findByRole('alert')).toHaveTextContent(/session could not be confirmed/);
    expect(screen.queryByText('Done')).not.toBeInTheDocument();
    expect(screen.getByRole('button', { name: 'Approve' })).toBeInTheDocument();
  });

  it('clears the resume flag once shown to a signed-in user', async () => {
    markDevicePending();
    renderPage();
    await waitFor(() => expect(hasDevicePending()).toBe(false));
  });
});

describe('DevicePage signed out', () => {
  beforeEach(() => signIn(false));

  it('flags the resume and keeps no code, even from a ?code= link', async () => {
    renderPage('/device?code=WDJB-MJHT');
    expect(screen.getByText('Sign in to continue')).toBeInTheDocument();
    await waitFor(() => expect(hasDevicePending()).toBe(true));
    expect(sessionStorage.getItem(DEVICE_PENDING_KEY)).not.toContain('WDJB');
    expect(lookup).not.toHaveBeenCalled();

    fireEvent.click(screen.getByRole('button', { name: 'Log in' }));
    expect(await screen.findByTestId('login')).toBeInTheDocument();
  });

  it('waits for the session to settle before choosing', () => {
    useAuthStore.setState({ _hasHydrated: true, isRefreshing: true });
    renderPage();
    expect(screen.queryByText('Sign in to continue')).not.toBeInTheDocument();
    expect(screen.getByRole('status')).toBeInTheDocument();
  });
});
