import { Plus } from 'lucide-react';
import React, { useState } from 'react';
import { useTranslation } from 'react-i18next';
import { useNavigate } from 'react-router-dom';
import { toast } from 'sonner';
import { Button, DataTable, Spinner } from '@/presentation/components/ui';
import type { TableColumn, TableRow } from '@/presentation/components/ui';
import { useDateFormatter } from '@/shared/utils/dateFormatter';
import { useCreateTenant, useTenantsOverview } from '../../hooks/useTenants';
import { RoleBadge } from './RoleBadge';
import { initialOf } from './roles';

export const OrganizationsPage: React.FC = () => {
  const { t } = useTranslation('organizations');
  const navigate = useNavigate();
  const { format: formatDate } = useDateFormatter();
  const { overview, isLoading } = useTenantsOverview();
  const createTenant = useCreateTenant();

  const [name, setName] = useState('');
  const [isCreating, setIsCreating] = useState(false);

  const handleCreate = async () => {
    const trimmed = name.trim();
    if (!trimmed) return;

    setIsCreating(true);
    try {
      const created = await createTenant.mutateAsync({ name: trimmed, slug: '' });
      toast.success(t('create.success'));
      setName('');
      navigate(`/orgs/${created.id}`);
    } catch {
      toast.error(t('create.error'));
    } finally {
      setIsCreating(false);
    }
  };

  const columns: TableColumn[] = [
    { id: 'organization', label: t('list.organization') },
    { id: 'role', label: t('list.role') },
    { id: 'members', label: t('list.members'), align: 'right' },
    { id: 'created', label: t('list.created') },
  ];

  const rows: TableRow[] = overview.map(({ tenant, role, memberCount }) => ({
    tenantId: tenant.id,
    organization: (
      <div className="flex min-w-0 items-center gap-3">
        <span className="flex size-8 flex-none items-center justify-center rounded-lg bg-primary font-mono text-xs font-semibold text-primary-fg">
          {initialOf(tenant.name)}
        </span>
        <div className="min-w-0">
          <div className="truncate font-medium text-text-primary">{tenant.name}</div>
          <div className="truncate text-xs text-text-muted">{tenant.description || tenant.slug}</div>
        </div>
      </div>
    ),
    role: role ? <RoleBadge role={role} /> : '—',
    members: memberCount ?? '—',
    created: <span className="whitespace-nowrap">{formatDate(tenant.createdAt)}</span>,
  }));

  return (
    <div className="flex flex-col gap-6">
      <div className="flex flex-wrap items-center gap-3">
        <div className="min-w-[220px] flex-1">
          <h1 className="text-2xl font-bold tracking-tight text-text-primary">{t('title')}</h1>
          <p className="text-sm text-text-secondary">{t('subtitle')}</p>
        </div>
        <input
          value={name}
          onChange={(event) => setName(event.target.value)}
          onKeyDown={(event) => {
            if (event.key === 'Enter') void handleCreate();
          }}
          placeholder={t('create.namePlaceholder')}
          className="w-56 rounded-lg border border-border bg-background px-3 py-2 text-sm text-text-primary outline-none focus-visible:ring-2 focus-visible:ring-primary"
        />
        <Button
          variant="primary"
          icon={<Plus className="h-4 w-4" />}
          onClick={() => void handleCreate()}
          isLoading={isCreating}
          disabled={!name.trim()}
        >
          {t('create.submit')}
        </Button>
      </div>

      {isLoading ? (
        <div className="flex justify-center py-16 text-text-muted">
          <Spinner />
        </div>
      ) : overview.length === 0 ? (
        <div className="rounded-xl border border-border bg-surface px-6 py-16 text-center text-text-secondary">
          {t('empty')}
        </div>
      ) : (
        <DataTable
          columns={columns}
          rows={rows}
          rowKey={(row) => String(row.tenantId)}
          onRowClick={(row) => {
            const tenantId = row.tenantId;
            if (typeof tenantId === 'string') navigate(`/orgs/${tenantId}`);
          }}
        />
      )}
    </div>
  );
};
