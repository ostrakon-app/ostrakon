import { QueryClient, QueryClientProvider } from '@tanstack/react-query';
import { render, screen } from '@testing-library/react';
import { MemoryRouter, Route, Routes } from 'react-router-dom';
import '@/shared/i18n';
import type { TenantInvitationPreview } from '@/domain/entities/Tenant';
import { useAuthStore } from '@/presentation/stores/authStore';
import { AcceptInvitationPage } from '../AcceptInvitationPage';

const { previewInvitation } = vi.hoisted(() => ({ previewInvitation: vi.fn() }));

vi.mock('@/infrastructure/api/tenantApi', () => ({ tenantApi: { previewInvitation } }));

const preview = (inviterDisplayName?: string): TenantInvitationPreview => ({
  tenantId: 'tenant-1',
  tenantName: 'Acme',
  tenantSlug: 'acme',
  role: 'member',
  expiresAt: '2026-02-01T00:00:00Z',
  inviterDisplayName,
});

const renderPage = () =>
  render(
    <QueryClientProvider client={new QueryClient({ defaultOptions: { queries: { retry: false } } })}>
      <MemoryRouter initialEntries={['/invitations/tok']}>
        <Routes>
          <Route path="/invitations/:token" element={<AcceptInvitationPage />} />
        </Routes>
      </MemoryRouter>
    </QueryClientProvider>,
  );

describe('AcceptInvitationPage inviter', () => {
  beforeEach(() => {
    vi.clearAllMocks();
    // The preview needs a logged-in account.
    useAuthStore.setState({
      accessToken: 'jwt',
      tokenExpiry: Date.now() + 600_000,
      _hasHydrated: true,
      isRefreshing: false,
    });
  });

  it('shows who invited you when the inviter set a display name', async () => {
    previewInvitation.mockResolvedValue(preview('Alice'));
    renderPage();

    expect(await screen.findByText('Invited by')).toBeInTheDocument();
    expect(screen.getByText('Alice')).toBeInTheDocument();
  });

  it('shows no inviter row when the inviter set none', async () => {
    previewInvitation.mockResolvedValue(preview());
    renderPage();

    expect(await screen.findByText('Accept invitation')).toBeInTheDocument();
    expect(screen.queryByText('Invited by')).not.toBeInTheDocument();
  });
});
