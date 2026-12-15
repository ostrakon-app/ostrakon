import { render, screen, waitFor } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import { MemoryRouter } from 'react-router-dom';
import '@/shared/i18n';
import { CliConfirmPage } from '../CliConfirmPage';

const { lookupCliConfirm, decideCliConfirm } = vi.hoisted(() => ({
  lookupCliConfirm: vi.fn(),
  decideCliConfirm: vi.fn(),
}));

vi.mock('@/infrastructure/api/authApi', () => ({ authApi: { lookupCliConfirm, decideCliConfirm } }));

const request = {
  username: 'alice',
  displayName: 'Alice',
  provider: 'Company SSO',
  client: 'ostra CLI',
  createdAt: '2026-12-15T10:00:00Z',
};

const renderPage = (url = '/cli/confirm?req=abc') =>
  render(
    <MemoryRouter initialEntries={[url]}>
      <CliConfirmPage />
    </MemoryRouter>,
  );

const hrefSetter = vi.fn();
const realLocation = window.location;

beforeEach(() => {
  vi.clearAllMocks();
  Object.defineProperty(window, 'location', {
    configurable: true,
    value: {
      ...realLocation,
      set href(v: string) {
        hrefSetter(v);
      },
    },
  });
});

afterEach(() => {
  Object.defineProperty(window, 'location', { configurable: true, value: realLocation });
});

describe('CliConfirmPage', () => {
  it('shows who the CLI would be signed in as and the warning', async () => {
    lookupCliConfirm.mockResolvedValue(request);
    renderPage();

    expect(await screen.findByRole('heading', { name: /alice/ })).toBeInTheDocument();
    expect(screen.getByText('Company SSO')).toBeInTheDocument();
    expect(screen.getByText('ostra CLI')).toBeInTheDocument();
    expect(screen.getByText(/Only continue if you just ran ostra login on this computer/)).toBeInTheDocument();
    expect(lookupCliConfirm).toHaveBeenCalledWith('abc');
    expect(hrefSetter).not.toHaveBeenCalled();
  });

  it('Continue sends the CLI to the returned loopback URL', async () => {
    lookupCliConfirm.mockResolvedValue(request);
    decideCliConfirm.mockResolvedValue('http://127.0.0.1:53412/?code=c1&state=s1');
    renderPage();

    await userEvent.click(await screen.findByRole('button', { name: 'Continue' }));

    await waitFor(() => expect(hrefSetter).toHaveBeenCalledWith('http://127.0.0.1:53412/?code=c1&state=s1'));
    expect(decideCliConfirm).toHaveBeenCalledWith('abc', true);
  });

  it('Cancel sends the CLI the access_denied URL', async () => {
    lookupCliConfirm.mockResolvedValue(request);
    decideCliConfirm.mockResolvedValue('http://[::1]:53412/?error=access_denied&state=s1');
    renderPage();

    await userEvent.click(await screen.findByRole('button', { name: 'Cancel' }));

    await waitFor(() => expect(hrefSetter).toHaveBeenCalledWith('http://[::1]:53412/?error=access_denied&state=s1'));
    expect(decideCliConfirm).toHaveBeenCalledWith('abc', false);
  });

  it('never navigates to a URL that is not a loopback one', async () => {
    lookupCliConfirm.mockResolvedValue(request);
    decideCliConfirm.mockResolvedValue('https://evil.example/?code=c1');
    renderPage();

    await userEvent.click(await screen.findByRole('button', { name: 'Continue' }));

    expect(await screen.findByRole('alert')).toBeInTheDocument();
    expect(hrefSetter).not.toHaveBeenCalled();
  });

  it('shows the not found message on a 404 and no buttons', async () => {
    lookupCliConfirm.mockRejectedValue({ status: 404 });
    renderPage();

    expect(await screen.findByRole('alert')).toHaveTextContent(/unknown, expired or already used/);
    expect(screen.queryByRole('button', { name: 'Continue' })).not.toBeInTheDocument();
  });

  it('shows the unavailable message on a 503', async () => {
    lookupCliConfirm.mockRejectedValue({ status: 503 });
    renderPage();

    expect(await screen.findByRole('alert')).toHaveTextContent(/could not be checked/);
  });

  it('shows an error when the decision fails', async () => {
    lookupCliConfirm.mockResolvedValue(request);
    decideCliConfirm.mockRejectedValue({ status: 404 });
    renderPage();

    await userEvent.click(await screen.findByRole('button', { name: 'Continue' }));

    expect(await screen.findByRole('alert')).toHaveTextContent(/unknown, expired or already used/);
    expect(hrefSetter).not.toHaveBeenCalled();
  });

  it('without a request id it is not found and calls nothing', async () => {
    renderPage('/cli/confirm');

    expect(await screen.findByRole('alert')).toBeInTheDocument();
    expect(lookupCliConfirm).not.toHaveBeenCalled();
  });
});
