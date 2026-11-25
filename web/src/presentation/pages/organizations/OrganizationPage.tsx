import { ArrowLeftRight, Check } from 'lucide-react';
import React, { useState } from 'react';
import { useTranslation } from 'react-i18next';
import { useNavigate, useParams } from 'react-router-dom';
import { Button, NotFound, Spinner, Tabs } from '@/presentation/components/ui';
import type { TabItem } from '@/presentation/components/ui';
import { resolveChartColor } from '@/shared/utils/chartColor';
import { useTenant, useTenantInvitations, useTenantMembers } from '../../hooks/useTenants';
import { useWorkspaceStore } from '../../stores/workspaceStore';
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
  // Invitations are only listable by owners/admins, so the query stays off for
  // everyone else (the tab is not rendered for them either).
  const canManage = tenant ? isAdmin(tenant.role) : false;
  const { data: invitations = [] } = useTenantInvitations(canManage ? tenantId : '');

  const activeWorkspaceId = useWorkspaceStore((state) => state.activeWorkspaceId);
  const setActiveWorkspace = useWorkspaceStore((state) => state.setActiveWorkspace);

  const [activeTab, setActiveTab] = useState('members');

  if (isLoading) {
    return (
      <div className="flex justify-center py-16 text-text-secondary">
        <Spinner />
      </div>
    );
  }

  if (!tenant) {
    return <NotFound onBack={() => navigate('/orgs')} backLabel={t('title')} />;
  }

  const role = tenant.role;
  const isCurrentWorkspace = activeWorkspaceId === tenantId;
  const triggerCount = tenant.triggerCount ?? 0;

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
      label: (
        <span className="flex items-center gap-1.5">
          {t('detail.tabs.invitations')}
          <span className="rounded-full bg-surface-hover px-1.5 font-mono text-xs text-text-secondary">
            {invitations.length}
          </span>
        </span>
      ),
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
        <span
          className={`flex size-10 flex-none items-center justify-center rounded-lg font-mono text-xl font-semibold ${
            tenant.color ? resolveChartColor(tenant.color).tileTextClass : 'bg-primary text-primary-fg'
          }`}
          style={tenant.color ? { backgroundColor: resolveChartColor(tenant.color).cssVar } : undefined}
        >
          {initialOf(tenant.name)}
        </span>
        <div className="min-w-[220px] flex-1">
          <div className="flex flex-wrap items-center gap-2">
            <h1 className="text-2xl font-bold tracking-tight text-text-primary">{tenant.name}</h1>
            <RoleBadge role={role} />
          </div>
          <div className="text-sm text-text-secondary">
            <span className="font-mono">{tenant.slug}</span>
            <span className="mx-1.5 text-text-secondary">·</span>
            <span>{t('detail.membersCount', { count: members.length })}</span>
            <span className="mx-1.5 text-text-secondary">·</span>
            <span>{t('detail.triggersCount', { count: triggerCount })}</span>
          </div>
        </div>
        {isCurrentWorkspace ? (
          <span className="flex items-center gap-1.5 text-sm font-semibold text-accent-live">
            <Check className="size-3.5" />
            {t('detail.currentWorkspace')}
          </span>
        ) : (
          <Button
            variant="outline"
            icon={<ArrowLeftRight className="size-4" />}
            onClick={() => setActiveWorkspace(tenantId)}
          >
            {t('detail.switchWorkspace')}
          </Button>
        )}
      </div>

      <Tabs items={tabs} value={activeTab} onValueChange={setActiveTab} />
    </div>
  );
};
