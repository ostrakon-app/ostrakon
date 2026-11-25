import { ChevronRight, Plus } from 'lucide-react';
import React, { useState } from 'react';
import { useTranslation } from 'react-i18next';
import { useNavigate } from 'react-router-dom';
import { toast } from 'sonner';
import { Button, DataTable, Spinner } from '@/presentation/components/ui';
import type { TableColumn, TableRow } from '@/presentation/components/ui';
import { resolveChartColor } from '@/shared/utils/chartColor';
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
    { id: 'triggers', label: t('list.triggers'), align: 'right' },
    { id: 'created', label: t('list.created') },
    { id: 'actions', label: '', align: 'right' },
  ];

  const rows: TableRow[] = overview.map(({ tenant, role, memberCount, triggerCount }) => ({
    tenantId: tenant.id,
    organization: (
      <div className="flex min-w-0 items-center gap-3">
        <span
          className={`flex size-7 flex-none items-center justify-center rounded-md font-mono text-base font-semibold ${
            tenant.color ? resolveChartColor(tenant.color).tileTextClass : 'bg-primary text-primary-fg'
          }`}
          style={tenant.color ? { backgroundColor: resolveChartColor(tenant.color).cssVar } : undefined}
        >
          {initialOf(tenant.name)}
        </span>
        <div className="min-w-0">
          <div className="truncate font-medium text-text-primary">{tenant.name}</div>
          <div className="truncate text-xs text-text-secondary">{tenant.description || tenant.slug}</div>
        </div>
      </div>
    ),
    role: role ? <RoleBadge role={role} /> : '—',
    members: memberCount ?? '—',
    triggers: triggerCount ?? '—',
    created: <span className="whitespace-nowrap">{formatDate(tenant.createdAt)}</span>,
    actions: <ChevronRight className="ml-auto size-4 text-text-secondary" />,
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
          className="w-56 rounded-md border border-border bg-background px-3 py-2 text-sm text-text-primary outline-none focus-visible:ring-2 focus-visible:ring-primary"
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
        <div className="flex justify-center py-16 text-text-secondary">
          <Spinner />
        </div>
      ) : (
        <DataTable
          columns={columns}
          rows={rows}
          emptyMessage={t('empty')}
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
