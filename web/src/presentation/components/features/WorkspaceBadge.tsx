import { Building2, User, Users } from 'lucide-react';
import React from 'react';
import { useTranslation } from 'react-i18next';
import { useAuthStore } from '../../stores/authStore';
import { Badge } from '../ui/Badge';

interface WorkspaceBadgeProps {
  ownerType?: string;
  ownerId?: string;
  // Organization name (owner=all list), for tenant-owned items.
  ownerName?: string;
  className?: string;
}

// Discreet workspace tag of a list row in the All workspace: the organization
// name, Personal, or Shared for an item another account shared by grant.
export const WorkspaceBadge: React.FC<WorkspaceBadgeProps> = ({
  ownerType,
  ownerId,
  ownerName,
  className,
}) => {
  const { t } = useTranslation('common');
  const accountId = useAuthStore((s) => s.account?.id);

  if (ownerType === 'tenant') {
    return (
      <Badge
        variant="info"
        icon={<Building2 className="size-3 shrink-0" aria-hidden="true" />}
        className={`max-w-full ${className ?? ''}`}
      >
        <span className="min-w-0 truncate">{ownerName || t('workspace.organization')}</span>
      </Badge>
    );
  }

  if (ownerType === 'system') return null;

  const shared = !!ownerId && !!accountId && ownerId !== accountId;
  return (
    <Badge
      variant="neutral"
      icon={
        shared ? (
          <Users className="size-3 shrink-0" aria-hidden="true" />
        ) : (
          <User className="size-3 shrink-0" aria-hidden="true" />
        )
      }
      className={`max-w-full ${className ?? ''}`}
    >
      <span className="min-w-0 truncate">
        {shared ? t('workspace.shared') : t('workspace.personal')}
      </span>
    </Badge>
  );
};
