import React, { useState } from 'react';
import { useTranslation } from 'react-i18next';
import { useNavigate, useParams } from 'react-router-dom';
import { NotFound, Spinner, Tabs } from '@/presentation/components/ui';
import type { TabItem } from '@/presentation/components/ui';
import { useTenant, useTenantMembers } from '../../hooks/useTenants';
import { InvitationsTab } from './InvitationsTab';
import { MembersTab } from './MembersTab';
import { RoleBadge } from './RoleBadge';
import { initialOf, isAdmin } from './roles';
import { SettingsTab } from './SettingsTab';

export const OrganizationPage: React.FC = () => {
  const { t } = useTranslation('organizations');
  const { id } = useParams<{ id: string }>();
  const navigate = useNavigate();
  const tenantId = id ?? '';

  const { data: tenant, isLoading } = useTenant(tenantId);
  const { data: members = [] } = useTenantMembers(tenantId);

  const [activeTab, setActiveTab] = useState('members');

  if (isLoading) {
    return (
      <div className="flex justify-center py-16 text-text-muted">
        <Spinner />
      </div>
    );
  }

  if (!tenant) {
    return <NotFound onBack={() => navigate('/orgs')} backLabel={t('title')} />;
  }

  const role = tenant.role;
  const canManage = isAdmin(role);

  const tabs: TabItem[] = [
    {
      id: 'members',
      label: (
        <span className="flex items-center gap-1.5">
          {t('detail.tabs.members')}
          <span className="rounded-full bg-surface-hover px-1.5 font-mono text-xs text-text-secondary">
            {members.length}
          </span>
        </span>
      ),
      content: (
        <MembersTab tenantId={tenantId} role={role} onInvite={() => setActiveTab('invitations')} />
      ),
    },
  ];
  if (canManage) {
    tabs.push({
      id: 'invitations',
      label: t('detail.tabs.invitations'),
      content: <InvitationsTab tenantId={tenantId} role={role} />,
    });
  }
  tabs.push({
    id: 'settings',
    label: t('detail.tabs.settings'),
    content: <SettingsTab tenantId={tenantId} tenant={tenant} role={role} />,
  });

  return (
    <div className="flex flex-col gap-5">
      <div className="flex flex-wrap items-center gap-3">
        <span className="flex size-10 flex-none items-center justify-center rounded-lg bg-primary font-mono text-lg font-semibold text-primary-fg">
          {initialOf(tenant.name)}
        </span>
        <div className="min-w-[220px] flex-1">
          <div className="flex flex-wrap items-center gap-2">
            <h1 className="text-2xl font-bold tracking-tight text-text-primary">{tenant.name}</h1>
            <RoleBadge role={role} />
          </div>
          <div className="text-sm text-text-secondary">
            <span className="font-mono text-xs">{tenant.slug}</span>
            <span className="mx-1.5 text-text-muted">·</span>
            {t('detail.membersCount', { count: members.length })}
          </div>
        </div>
      </div>

      <Tabs items={tabs} value={activeTab} onValueChange={setActiveTab} />
    </div>
  );
};
