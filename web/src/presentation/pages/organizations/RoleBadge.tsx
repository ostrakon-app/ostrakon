import React from 'react';
import { useTranslation } from 'react-i18next';
import { Badge } from '@/presentation/components/ui';
import { TenantRole } from '../../../domain/entities/Tenant';

type RoleVariant = 'primary' | 'info' | 'neutral';

const ROLE_VARIANT: Record<TenantRole, RoleVariant> = {
  owner: 'primary',
  admin: 'info',
  member: 'neutral',
  viewer: 'neutral',
};

export const RoleBadge: React.FC<{ role: TenantRole }> = ({ role }) => {
  const { t } = useTranslation('organizations');

  return <Badge variant={ROLE_VARIANT[role]}>{t(`roles.${role}`)}</Badge>;
};
