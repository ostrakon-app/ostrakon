import { Copy, Link2, Trash2 } from 'lucide-react';
import React, { useState } from 'react';
import { useTranslation } from 'react-i18next';
import { toast } from 'sonner';
import { Badge, Button, ConfirmDialog, DataTable } from '@/presentation/components/ui';
import type { TableColumn, TableRow } from '@/presentation/components/ui';
import { useDateFormatter } from '@/shared/utils/dateFormatter';
import { TenantInvitation, TenantRole } from '../../../domain/entities/Tenant';
import { useCreateTenantInvitation, useRevokeTenantInvitation, useTenantInvitations } from '../../hooks/useTenants';
import { assignableRoles } from './roles';

interface InvitationsTabProps {
  tenantId: string;
  role: TenantRole;
}

const EXPIRY_HOURS: Record<string, number> = {
  '1': 24,
  '7': 168,
  '30': 720,
};

type InvitationStatus = 'active' | 'used' | 'expired';

const statusOf = (invitation: TenantInvitation): InvitationStatus => {
  if (invitation.usedAt) return 'used';
  if (new Date(invitation.expiresAt).getTime() < Date.now()) return 'expired';
  return 'active';
};

const STATUS_VARIANT: Record<InvitationStatus, 'success' | 'neutral' | 'error'> = {
  active: 'success',
  used: 'neutral',
  expired: 'error',
};

export const InvitationsTab: React.FC<InvitationsTabProps> = ({ tenantId, role: callerRole }) => {
  const { t } = useTranslation('organizations');
  const { format: formatDate } = useDateFormatter();
  const { data: invitations = [], isLoading } = useTenantInvitations(tenantId);
  const createInvitation = useCreateTenantInvitation();
  const revokeInvitation = useRevokeTenantInvitation();

  const [role, setRole] = useState<TenantRole>('member');
  const [expiry, setExpiry] = useState('7');
  const [fresh, setFresh] = useState<TenantInvitation | null>(null);
  const [invitationToRevoke, setInvitationToRevoke] = useState<TenantInvitation | null>(null);

  const handleCreate = async () => {
    try {
      const created = await createInvitation.mutateAsync({
        tenantId,
        data: { role, expiresIn: EXPIRY_HOURS[expiry] },
      });
      setFresh(created);
      toast.success(t('invitations.createSuccess'));
    } catch {
      toast.error(t('invitations.createError'));
    }
  };

  const handleCopy = async () => {
    if (!fresh) return;
    const url = `${window.location.origin}/#/invitations/${fresh.token}`;
    await navigator.clipboard.writeText(url);
    toast.success(t('invitations.copied'));
  };

  // The list endpoint only returns a token preview and never the full token
  // (`resp.Token = ""` server-side), so a row link can only be copied when the
  // full token is known. The button stays visible but disabled otherwise.
  const copyLinkOf = async (invitation: TenantInvitation) => {
    if (!invitation.token) return;
    await navigator.clipboard.writeText(
      `${window.location.origin}/#/invitations/${invitation.token}`,
    );
    toast.success(t('invitations.copied'));
  };

  const handleRevoke = async () => {
    if (!invitationToRevoke) return;
    try {
      await revokeInvitation.mutateAsync({ tenantId, invitationId: invitationToRevoke.id });
      toast.success(t('invitations.revokeSuccess'));
    } catch {
      toast.error(t('invitations.revokeError'));
    } finally {
      setInvitationToRevoke(null);
    }
  };

  const columns: TableColumn[] = [
    { id: 'link', label: t('invitations.columns.link') },
    { id: 'role', label: t('invitations.columns.role') },
    { id: 'status', label: t('invitations.columns.status') },
    { id: 'expires', label: t('invitations.columns.expires') },
    { id: 'actions', label: '' },
  ];

  const rows: TableRow[] = invitations.map((invitation) => {
    const status = statusOf(invitation);
    const canRevoke = status === 'active';

    return {
      invitationId: invitation.id,
      link: (
        <div className="flex min-w-0 items-center gap-2">
          <Link2 className="h-4 w-4 flex-none text-text-secondary" />
          <span className="truncate font-mono text-xs text-text-primary" title={invitation.tokenPreview}>
            {invitation.tokenPreview ?? '—'}
          </span>
        </div>
      ),
      role: <span className="capitalize text-text-secondary">{t(`roles.${invitation.role}`)}</span>,
      status: <Badge variant={STATUS_VARIANT[status]}>{t(`invitations.status.${status}`)}</Badge>,
      expires: <span className="whitespace-nowrap">{formatDate(invitation.expiresAt)}</span>,
      actions: (
        <div className="flex justify-end gap-2.5">
          <button
            type="button"
            onClick={() => void copyLinkOf(invitation)}
            disabled={!invitation.token}
            aria-label={t('invitations.copyLink')}
            title={invitation.token ? t('invitations.copyLink') : t('invitations.copyUnavailable')}
            className="rounded-sm p-1.5 text-text-secondary outline-none transition-colors hover:bg-surface-hover hover:text-text-primary focus-visible:ring-2 focus-visible:ring-primary disabled:cursor-not-allowed disabled:opacity-40"
          >
            <Copy className="h-4 w-4" />
          </button>
          {canRevoke && (
            <button
              type="button"
              onClick={() => setInvitationToRevoke(invitation)}
              aria-label={t('invitations.revoke')}
              title={t('invitations.revoke')}
              className="rounded-sm p-1.5 text-text-secondary outline-none transition-colors hover:bg-error/10 hover:text-error focus-visible:ring-2 focus-visible:ring-primary"
            >
              <Trash2 className="h-4 w-4" />
            </button>
          )}
        </div>
      ),
    };
  });

  return (
    <div className="flex flex-col gap-4">
      <div className="flex flex-col gap-3 rounded-lg border border-border bg-surface p-4">
        <div className="flex flex-wrap items-center gap-3">
          <span className="text-sm text-text-secondary">{t('invitations.role')}</span>
          <select
            value={role}
            onChange={(event) => setRole(event.target.value as TenantRole)}
            className="rounded-md border border-border bg-background px-2 py-1.5 text-sm text-text-primary outline-none focus-visible:ring-2 focus-visible:ring-primary"
          >
            {assignableRoles(callerRole).map((option) => (
              <option key={option} value={option}>
                {t(`roles.${option}`)}
              </option>
            ))}
          </select>
          <select
            value={expiry}
            onChange={(event) => setExpiry(event.target.value)}
            className="rounded-md border border-border bg-background px-2 py-1.5 text-sm text-text-primary outline-none focus-visible:ring-2 focus-visible:ring-primary"
          >
            <option value="1">{t('invitations.expiryOptions.1day')}</option>
            <option value="7">{t('invitations.expiryOptions.7days')}</option>
            <option value="30">{t('invitations.expiryOptions.30days')}</option>
          </select>
          <div className="flex-1" />
          <Button
            variant="primary"
            icon={<Link2 className="h-4 w-4" />}
            onClick={() => void handleCreate()}
            isLoading={createInvitation.isPending}
          >
            {t('invitations.create')}
          </Button>
        </div>

        {fresh && (
          <div className="flex flex-col gap-2 rounded-md border border-primary bg-background p-3">
            <div className="flex items-center gap-2">
              <Link2 className="h-4 w-4 text-primary" />
              <span className="flex-1 font-medium text-text-primary">{t('invitations.createdTitle')}</span>
              <span className="text-xs text-text-muted">{formatDate(fresh.expiresAt)}</span>
            </div>
            <div className="flex items-center gap-2">
              <span className="min-w-0 flex-1 break-all font-mono text-xs text-text-primary">
                {`${window.location.origin}/#/invitations/${fresh.token}`}
              </span>
              <Button variant="secondary" icon={<Copy className="h-4 w-4" />} onClick={() => void handleCopy()}>
                {t('invitations.copy')}
              </Button>
            </div>
            <p className="text-xs text-text-muted">{t('invitations.notice')}</p>
          </div>
        )}
      </div>

      {isLoading ? (
        <p className="py-8 text-center text-text-muted">{t('loading')}</p>
      ) : invitations.length === 0 ? (
        <div className="rounded-lg border border-border bg-surface px-6 py-10 text-center text-text-secondary">
          {t('invitations.empty')}
        </div>
      ) : (
        <DataTable columns={columns} rows={rows} rowKey={(row) => String(row.invitationId)} />
      )}

      <ConfirmDialog
        open={invitationToRevoke !== null}
        onOpenChange={(open) => {
          if (!open) setInvitationToRevoke(null);
        }}
        title={t('invitations.revokeTitle')}
        consequence={t('invitations.revokeConsequence')}
        confirmLabel={t('invitations.revoke')}
        onConfirm={() => void handleRevoke()}
        isLoading={revokeInvitation.isPending}
      />
    </div>
  );
};
