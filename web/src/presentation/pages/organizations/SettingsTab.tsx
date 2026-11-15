import { ArrowLeftRight, LogOut, Trash2 } from 'lucide-react';
import React, { useEffect, useState } from 'react';
import { useTranslation } from 'react-i18next';
import { useNavigate } from 'react-router-dom';
import { toast } from 'sonner';
import { Button, ConfirmDialog } from '@/presentation/components/ui';
import { Tenant, TenantRole } from '../../../domain/entities/Tenant';
import {
  useDeleteTenant,
  useLeaveTenant,
  useUpdateTenant,
} from '../../hooks/useTenants';
import { useTransferTrigger, useTriggers } from '../../hooks/useTriggers';
import { RoleBadge } from './RoleBadge';
import { isAdmin } from './roles';

interface SettingsTabProps {
  tenantId: string;
  tenant: Tenant;
  role: TenantRole;
}

export const SettingsTab: React.FC<SettingsTabProps> = ({ tenantId, tenant, role }) => {
  const { t } = useTranslation('organizations');
  const navigate = useNavigate();
  const updateTenant = useUpdateTenant();
  const deleteTenant = useDeleteTenant();
  const leaveTenant = useLeaveTenant();
  const transferTrigger = useTransferTrigger();
  // The web Trigger entity has no ownerType, so this list cannot be filtered to
  // account-owned triggers only (a shared trigger will 403 server-side). Proper
  // filtering depends on BEC-97 exposing owner_type/owner_id on triggers.
  const { data: triggers = [] } = useTriggers();

  const [name, setName] = useState(tenant.name);
  const [description, setDescription] = useState(tenant.description ?? '');
  const [triggerId, setTriggerId] = useState('');
  const [confirmLeave, setConfirmLeave] = useState(false);
  const [confirmDelete, setConfirmDelete] = useState(false);

  // Keep the form in sync when the tenant is renamed elsewhere or after a save
  // refetch. Only resets when the server values actually change, so in-flight
  // edits are not clobbered by background refetches.
  useEffect(() => {
    setName(tenant.name);
    setDescription(tenant.description ?? '');
  }, [tenant.name, tenant.description]);

  const canManage = isAdmin(role);
  const owner = role === 'owner';

  const handleSave = async () => {
    if (!name.trim()) return;
    try {
      await updateTenant.mutateAsync({ tenantId, data: { name: name.trim(), description } });
      toast.success(t('settings.saveSuccess'));
    } catch {
      toast.error(t('settings.saveError'));
    }
  };

  const handleLeave = async () => {
    try {
      await leaveTenant.mutateAsync(tenantId);
      toast.success(t('settings.leaveSuccess'));
      navigate('/orgs');
    } catch {
      toast.error(t('settings.leaveError'));
    } finally {
      setConfirmLeave(false);
    }
  };

  const handleDelete = async () => {
    try {
      await deleteTenant.mutateAsync({ tenantId, data: { transferTriggers: true } });
      toast.success(t('settings.deleteSuccess'));
      navigate('/orgs');
    } catch {
      toast.error(t('settings.deleteError'));
    } finally {
      setConfirmDelete(false);
    }
  };

  const handleTransfer = async () => {
    if (!triggerId) return;
    try {
      await transferTrigger.mutateAsync({
        triggerId,
        data: { targetType: 'tenant', targetId: tenantId },
      });
      toast.success(t('settings.transfer.success'));
      setTriggerId('');
    } catch {
      toast.error(t('settings.transfer.error'));
    }
  };

  return (
    <div className="flex flex-col gap-6">
      <section>
        <h2 className="mb-2 text-xs uppercase tracking-widest text-text-muted">{t('settings.general')}</h2>
        <div className="flex flex-col gap-4 rounded-xl border border-border bg-surface p-4">
          <label className="flex flex-col gap-1.5">
            <span className="text-sm font-medium text-text-primary">{t('settings.name')}</span>
            <input
              value={name}
              onChange={(event) => setName(event.target.value)}
              disabled={!canManage}
              className="rounded-lg border border-border bg-background px-3 py-2 text-sm text-text-primary outline-none focus-visible:ring-2 focus-visible:ring-primary disabled:opacity-50"
            />
          </label>
          <label className="flex flex-col gap-1.5">
            <span className="text-sm font-medium text-text-primary">{t('settings.description')}</span>
            <input
              value={description}
              onChange={(event) => setDescription(event.target.value)}
              disabled={!canManage}
              className="rounded-lg border border-border bg-background px-3 py-2 text-sm text-text-primary outline-none focus-visible:ring-2 focus-visible:ring-primary disabled:opacity-50"
            />
          </label>
          <div className="flex flex-wrap items-center justify-between gap-3 border-t border-border pt-3">
            <span className="text-sm text-text-secondary">{t('settings.tenantId')}</span>
            <span className="break-all font-mono text-xs text-text-primary">{tenantId}</span>
          </div>
          <div className="flex flex-wrap items-center justify-between gap-3">
            <span className="text-sm text-text-secondary">{t('settings.slug')}</span>
            <span className="font-mono text-xs text-text-primary">{tenant.slug}</span>
          </div>
          {canManage && (
            <div className="flex justify-end border-t border-border pt-3">
              <Button variant="primary" onClick={() => void handleSave()} isLoading={updateTenant.isPending}>
                {t('settings.save')}
              </Button>
            </div>
          )}
        </div>
      </section>

      <section>
        <h2 className="mb-2 text-xs uppercase tracking-widest text-text-muted">{t('settings.membership')}</h2>
        <div className="flex flex-wrap items-center gap-3 rounded-xl border border-border bg-surface p-4">
          <p className="flex min-w-[200px] flex-1 items-center gap-2 text-sm text-text-secondary">
            <span>{t('settings.yourRole')}</span>
            <RoleBadge role={role} />
          </p>
          {owner ? (
            <span className="text-sm text-text-muted">{t('settings.ownerCannotLeave')}</span>
          ) : (
            <Button variant="outline" icon={<LogOut className="h-4 w-4" />} onClick={() => setConfirmLeave(true)}>
              {t('settings.leave')}
            </Button>
          )}
        </div>
      </section>

      {canManage && (
        <section>
          <h2 className="mb-2 text-xs uppercase tracking-widest text-text-muted">{t('settings.transfer.title')}</h2>
          <div className="flex flex-col gap-3 rounded-xl border border-border bg-surface p-4">
            <p className="text-sm text-text-secondary">{t('settings.transfer.description')}</p>
            {triggers.length === 0 ? (
              <p className="text-sm text-text-muted">{t('settings.transfer.empty')}</p>
            ) : (
              <div className="flex flex-wrap items-center gap-3">
                <select
                  value={triggerId}
                  onChange={(event) => setTriggerId(event.target.value)}
                  className="min-w-[200px] flex-1 rounded-lg border border-border bg-background px-2 py-2 text-sm text-text-primary outline-none focus-visible:ring-2 focus-visible:ring-primary"
                >
                  <option value="">{t('settings.transfer.select')}</option>
                  {triggers.map((trigger) => (
                    <option key={trigger.id} value={trigger.id}>
                      {trigger.name}
                    </option>
                  ))}
                </select>
                <Button
                  variant="secondary"
                  icon={<ArrowLeftRight className="h-4 w-4" />}
                  onClick={() => void handleTransfer()}
                  disabled={!triggerId}
                  isLoading={transferTrigger.isPending}
                >
                  {t('settings.transfer.submit')}
                </Button>
              </div>
            )}
          </div>
        </section>
      )}

      {owner && (
        <section>
          <h2 className="mb-2 text-xs uppercase tracking-widest text-text-muted">{t('settings.danger')}</h2>
          <div className="flex flex-wrap items-center gap-3 rounded-xl border border-error bg-surface p-4">
            <p className="min-w-[200px] flex-1 text-sm text-error">{t('settings.deleteConsequence')}</p>
            <Button variant="destructive" icon={<Trash2 className="h-4 w-4" />} onClick={() => setConfirmDelete(true)}>
              {t('settings.delete')}
            </Button>
          </div>
        </section>
      )}

      <ConfirmDialog
        open={confirmLeave}
        onOpenChange={setConfirmLeave}
        title={t('settings.leaveTitle')}
        consequence={t('settings.leaveConsequence')}
        confirmLabel={t('settings.leave')}
        onConfirm={() => void handleLeave()}
        isLoading={leaveTenant.isPending}
      />

      <ConfirmDialog
        open={confirmDelete}
        onOpenChange={setConfirmDelete}
        title={t('settings.deleteTitle')}
        consequence={t('settings.deleteConsequence')}
        confirmLabel={t('settings.deleteConfirm')}
        onConfirm={() => void handleDelete()}
        isLoading={deleteTenant.isPending}
      />
    </div>
  );
};
