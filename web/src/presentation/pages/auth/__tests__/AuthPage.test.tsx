import { fireEvent, render, screen } from '@testing-library/react';
import { QueryClient, QueryClientProvider } from '@tanstack/react-query';
import { MemoryRouter } from 'react-router-dom';
import '@/shared/i18n';
import { AuthPage } from '../AuthPage';

const NOTICE = 'Your account is being deleted. This is permanent.';

const renderAt = (url: string) =>
  render(
    <QueryClientProvider client={new QueryClient()}>
      <MemoryRouter initialEntries={[url]}>
        <AuthPage mode="login" />
      </MemoryRouter>
    </QueryClientProvider>,
  );

describe('AuthPage deleted notice', () => {
  it('shows the notice with ?deleted=1', () => {
    renderAt('/auth/login?deleted=1');
    expect(screen.getByRole('status')).toHaveTextContent(NOTICE);
  });

  it('shows nothing without the param', () => {
    renderAt('/auth/login');
    expect(screen.queryByText(NOTICE)).not.toBeInTheDocument();
  });

  it.each(['0', 'true', '', '1x', '<b>1</b>'])('ignores a forged value %j', (value) => {
    renderAt(`/auth/login?deleted=${encodeURIComponent(value)}`);
    expect(screen.queryByText(NOTICE)).not.toBeInTheDocument();
  });

  it('can be dismissed and leaves the login form usable', () => {
    renderAt('/auth/login?deleted=1');
    fireEvent.click(screen.getByRole('button', { name: 'Dismiss' }));
    expect(screen.queryByText(NOTICE)).not.toBeInTheDocument();
    expect(screen.getByLabelText(/OSP/)).toBeInTheDocument();
  });
});
