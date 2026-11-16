import { fireEvent, render, screen, waitFor } from '@testing-library/react';
import React from 'react';
import '@/shared/i18n';
import { useWorkspaceStore } from '@/presentation/stores/workspaceStore';
import { CreateGroupModal } from '../CreateGroupModal';

const mocks = vi.hoisted(() => ({ mutateAsync: vi.fn() }));

vi.mock('@/presentation/hooks/useGroups', () => ({
  useCreateGroup: () => ({ mutateAsync: mocks.mutateAsync, isPending: false }),
}));

vi.mock('@/presentation/hooks/useTenants', () => ({
  useCreatableTenants: () => [{ id: 'org-1', name: 'Acme' }],
}));

vi.mock('sonner', () => ({ toast: { success: vi.fn(), error: vi.fn() } }));

const renderModal = () => render(<CreateGroupModal isOpen onClose={vi.fn()} />);

describe('CreateGroupModal', () => {
  beforeEach(() => {
    vi.clearAllMocks();
    mocks.mutateAsync.mockResolvedValue({ id: 'group-1' });
    useWorkspaceStore.getState().setActiveWorkspace('personal');
  });

  it('submits the picked icon and color', async () => {
    renderModal();

    fireEvent.change(screen.getByPlaceholderText('e.g. Claude Code Telemetry'), {
      target: { value: 'Homelab' },
    });
    fireEvent.click(screen.getByRole('radio', { name: 'Zap' }));
    fireEvent.click(screen.getByRole('radio', { name: 'Green' }));
    fireEvent.click(screen.getByRole('button', { name: 'Create Group' }));

    await waitFor(() =>
      expect(mocks.mutateAsync).toHaveBeenCalledWith({
        name: 'Homelab',
        color: '#22c55e',
        icon: 'zap',
        owner: 'personal',
      }),
    );
  });

  it('prefills Personal when the active workspace is All and never sends owner=all', async () => {
    useWorkspaceStore.getState().setActiveWorkspace('all');
    renderModal();

    expect(screen.getByRole('combobox', { name: 'Workspace' })).toHaveTextContent('Personal');

    fireEvent.change(screen.getByPlaceholderText('e.g. Claude Code Telemetry'), {
      target: { value: 'Homelab' },
    });
    fireEvent.click(screen.getByRole('button', { name: 'Create Group' }));

    await waitFor(() =>
      expect(mocks.mutateAsync).toHaveBeenCalledWith(expect.objectContaining({ owner: 'personal' })),
    );
  });

  it('creates in an organization picked from the All workspace', async () => {
    useWorkspaceStore.getState().setActiveWorkspace('all');
    renderModal();

    fireEvent.click(screen.getByRole('combobox', { name: 'Workspace' }));
    fireEvent.click(screen.getByRole('option', { name: 'Acme' }));
    fireEvent.change(screen.getByPlaceholderText('e.g. Claude Code Telemetry'), {
      target: { value: 'Homelab' },
    });
    fireEvent.click(screen.getByRole('button', { name: 'Create Group' }));

    await waitFor(() =>
      expect(mocks.mutateAsync).toHaveBeenCalledWith(
        expect.objectContaining({ owner: 'tenant:org-1' }),
      ),
    );
  });

  it('submits the tenant workspace owner', async () => {
    useWorkspaceStore.getState().setActiveWorkspace('org-1');
    renderModal();

    fireEvent.change(screen.getByPlaceholderText('e.g. Claude Code Telemetry'), {
      target: { value: 'Homelab' },
    });
    fireEvent.click(screen.getByRole('button', { name: 'Create Group' }));

    await waitFor(() =>
      expect(mocks.mutateAsync).toHaveBeenCalledWith(
        expect.objectContaining({ owner: 'tenant:org-1' }),
      ),
    );
  });

  it('previews the group name and the empty member hint', () => {
    renderModal();

    expect(screen.getByText('Untitled group')).toBeInTheDocument();
    expect(screen.getByText('0 triggers · add them from group settings')).toBeInTheDocument();

    fireEvent.change(screen.getByPlaceholderText('e.g. Claude Code Telemetry'), {
      target: { value: 'Homelab' },
    });

    expect(screen.getByText('Homelab')).toBeInTheDocument();
  });
});
