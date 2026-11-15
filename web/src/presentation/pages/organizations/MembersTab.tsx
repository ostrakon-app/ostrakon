import { Link2, Lock, UserMinus } from 'lucide-react';
import React, { useState } from 'react';
import { useTranslation } from 'react-i18next';
import { toast } from 'sonner';
import { Badge, Button, ConfirmDialog, DataTable } from '@/presentation/components/ui';
import type { TableColumn, TableRow } from '@/presentation/components/ui';
import { useDateFormatter } from '@/shared/utils/dateFormatter';
import { TenantMember, TenantRole } from '../../../domain/entities/Tenant';
import {
  useRemoveTenantMember,
  useTenantMembers,
  useUpdateMemberRole,
} from '../../hooks/useTenants';
import { useAuthStore } from '../../stores/authStore';
import { RoleBadge } from './RoleBadge';
import { assignableRoles, initialOf, isAdmin } from './roles';

interface MembersTabProps {
  tenantId: string;
  role: TenantRole;
  onInvite: () => void;
}

export const MembersTab: React.FC<MembersTabProps> = ({ tenantId, role, onInvite }) => {
  const { t } = useTranslation('organizations');
  const { format: formatDate } = useDateFormatter();
  const account = useAuthStore((state) => state.account);
  const { data: members = [], isLoading } = useTenantMembers(tenantId);
  const removeMember = useRemoveTenantMember();
  const updateMemberRole = useUpdateMemberRole();

  const [memberToRemove, setMemberToRemove] = useState<TenantMember | null>(null);

  const canManage = isAdmin(role);

  const roleOptions = (member: TenantMember): TenantRole[] => {
    const base = assignableRoles(role);
    return base.includes(member.role) ? base : [member.role, ...base];
  };

  const handleRoleChange = async (member: TenantMember, nextRole: TenantRole) => {
    if (nextRole === member.role) return;
    try {
      await updateMemberRole.mutateAsync({ tenantId, memberId: member.id, data: { role: nextRole } });
      toast.success(t('members.roleSuccess'));
    } catch {
      toast.error(t('members.roleError'));
    }
  };

  const handleRemove = async () => {
    if (!memberToRemove) return;
    try {
      await removeMember.mutateAsync({ tenantId, memberId: memberToRemove.id });
      toast.success(t('members.removeSuccess'));
    } catch {
      toast.error(t('members.removeError'));
    } finally {
      setMemberToRemove(null);
    }
  };

  const columns: TableColumn[] = [
    { id: 'member', label: t('members.columns.member') },
    { id: 'role', label: t('members.columns.role') },
    { id: 'joined', label: t('members.columns.joined') },
    { id: 'actions', label: '' },
  ];

  const rows: TableRow[] = members.map((member) => {
    const isSelf = member.accountId === account?.id;
    const isOwnerMember = member.role === 'owner';
    // Admins cannot manage peer admins; only owners can. The server enforces
    // this too (CanManageRole) — this keeps the UI honest.
    const canManageTarget = role === 'owner' || member.role !== 'admin';
    const editable = canManage && !isOwnerMember && !isSelf && canManageTarget;
    const removable = canManage && !isOwnerMember && !isSelf && canManageTarget;

    return {
      memberId: member.id,
      member: (
        <div className="flex min-w-0 items-center gap-3">
          <span className="flex size-7 flex-none items-center justify-center rounded-full border border-border bg-surface-hover font-mono text-xs font-semibold text-text-secondary">
            {initialOf(member.name ?? member.accountId)}
          </span>
          <div className="min-w-0">
            <div className="flex items-center gap-2">
              {member.name ? (
                <span className="truncate font-medium text-text-primary">{member.name}</span>
              ) : (
                // The member list only returns account ids today; keep the id
                // readable until the API resolves a display name.
                <span className="truncate font-mono text-xs text-text-primary">{member.accountId}</span>
              )}
              {isSelf && <Badge variant="primary">{t('members.you')}</Badge>}
            </div>
            {member.name && member.email && (
              <div className="truncate font-mono text-xs text-text-muted">{member.email}</div>
            )}
          </div>
        </div>
      ),
      role: isOwnerMember || !editable ? (
        <RoleBadge role={member.role} />
      ) : (
        <select
          value={member.role}
          onChange={(event) => void handleRoleChange(member, event.target.value as TenantRole)}
          className="rounded-md border border-border bg-background px-2 py-1 text-sm text-text-primary outline-none focus-visible:ring-2 focus-visible:ring-primary"
        >
          {roleOptions(member).map((option) => (
            <option key={option} value={option}>
              {t(`roles.${option}`)}
            </option>
          ))}
        </select>
      ),
      joined: <span className="whitespace-nowrap">{formatDate(member.joinedAt)}</span>,
      actions: removable ? (
        <div className="flex justify-end">
          <button
            type="button"
            onClick={() => setMemberToRemove(member)}
            aria-label={t('members.removeTitle')}
            title={t('members.removeTitle')}
            className="rounded-sm p-1.5 text-text-secondary outline-none transition-colors hover:bg-error/10 hover:text-error focus-visible:ring-2 focus-visible:ring-primary"
          >
            <UserMinus className="h-4 w-4" />
          </button>
        </div>
      ) : null,
    };
  });

  return (
    <div className="flex flex-col gap-4">
      {canManage ? (
        <div className="flex flex-wrap items-center gap-3">
          <p className="min-w-[200px] flex-1 text-sm text-text-secondary">{t('members.intro')}</p>
          <Button variant="primary" icon={<Link2 className="h-4 w-4" />} onClick={onInvite}>
            {t('members.createInvite')}
          </Button>
        </div>
      ) : (
        <div className="flex items-center gap-2 text-sm text-text-secondary">
          <Lock className="h-4 w-4" />
          <span>{t('members.readOnly')}</span>
        </div>
      )}

      {isLoading ? (
        <p className="py-8 text-center text-text-muted">{t('loading')}</p>
      ) : (
        <DataTable columns={columns} rows={rows} rowKey={(row) => String(row.memberId)} />
      )}

      <ConfirmDialog
        open={memberToRemove !== null}
        onOpenChange={(open) => {
          if (!open) setMemberToRemove(null);
        }}
        title={t('members.removeTitle')}
        consequence={t('members.removeConsequence')}
        confirmLabel={t('members.removeTitle')}
        onConfirm={() => void handleRemove()}
        isLoading={removeMember.isPending}
      />
    </div>
  );
};
