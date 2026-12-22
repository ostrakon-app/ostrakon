import { Building2, Globe, User } from 'lucide-react';
import React from 'react';
import { useTranslation } from 'react-i18next';
import { Trigger, TriggerOwnerType } from '../../../domain/entities/Trigger';
import { useTenants } from '../../hooks/useTenants';
import { Badge } from '../ui/Badge';

type OwnerBadgeVariant = 'neutral' | 'info' | 'warning';

const SHORT_ID_LENGTH = 8;

const OWNER_ICONS: Record<TriggerOwnerType, React.ReactNode> = {
  account: <User className="size-3 shrink-0" aria-hidden="true" />,
  tenant: <Building2 className="size-3 shrink-0" aria-hidden="true" />,
  system: <Globe className="size-3 shrink-0" aria-hidden="true" />,
};

const OWNER_VARIANTS: Record<TriggerOwnerType, OwnerBadgeVariant> = {
  account: 'neutral',
  tenant: 'info',
  system: 'warning',
};

interface TriggerOwnerBadgeProps {
  trigger: Pick<Trigger, 'ownerType' | 'ownerId' | 'accountId'>;
  className?: string;
}

export const TriggerOwnerBadge: React.FC<TriggerOwnerBadgeProps> = ({ trigger, className }) => {
  const { t } = useTranslation('triggers');
  const { data: tenants = [], isLoading } = useTenants();

  const ownerType = trigger.ownerType ?? 'account';
  const ownerId = trigger.ownerId ?? trigger.accountId;
  // Tenant names come from the tenants list: show the type alone while it loads
  // rather than flashing the raw id, and only fall back to the id once loaded
  // (the caller may not be a member of that tenant).
  const tenantName =
    ownerType === 'tenant' ? tenants.find((tenant) => tenant.id === ownerId)?.name : undefined;
  const resolvedTenant = tenantName ?? (isLoading ? undefined : ownerId);

  // A public-only reader gets no owner id: an account badge has nothing else to say.
  if (ownerType === 'account' && !ownerId) return null;

  let label: string;
  let ariaLabel: string;
  if (ownerType === 'tenant') {
    label = resolvedTenant
      ? t('settings.visibility.ownerTypes.tenantWith', { name: resolvedTenant })
      : t('settings.visibility.ownerTypes.tenant');
    ariaLabel = resolvedTenant
      ? t('settings.visibility.ownerTypes.tenantAria', { name: resolvedTenant })
      : t('settings.visibility.ownerTypes.tenant');
  } else if (ownerType === 'system') {
    label = t('settings.visibility.ownerTypes.system');
    ariaLabel = t('settings.visibility.ownerTypes.systemAria');
  } else {
    label = t('settings.visibility.ownerTypes.accountWith', {
      id: ownerId!.slice(0, SHORT_ID_LENGTH),
    });
    ariaLabel = t('settings.visibility.ownerTypes.accountAria', { id: ownerId });
  }

  return (
    <span role="img" aria-label={ariaLabel} className={`inline-flex ${className ?? ''}`}>
      <Badge
        variant={OWNER_VARIANTS[ownerType]}
        icon={OWNER_ICONS[ownerType]}
        title={ownerId}
        className="max-w-full"
      >
        <span className="min-w-0 truncate">{label}</span>
      </Badge>
    </span>
  );
};
