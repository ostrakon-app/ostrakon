import React from 'react';
import { useTranslation } from 'react-i18next';
import { Link } from 'react-router-dom';
import { WEB_BUILD } from '../../../shared/buildInfo';
import { commitsMismatch, versionLabel } from '../../../shared/utils/versionInfo';
import { useSystemInfo } from '../../hooks/useSystemInfo';

interface VersionBadgeProps {
  onNavigate?: () => void;
}

// Renders the local version at once; the mismatch state only appears once the
// API info is in. A failed fetch leaves it muted (no error surface).
export const VersionBadge: React.FC<VersionBadgeProps> = ({ onNavigate }) => {
  const { t } = useTranslation('common');
  const { data } = useSystemInfo();
  const mismatch = data !== undefined && commitsMismatch(WEB_BUILD.commit, data.commit);

  return (
    <Link
      to="/settings/about"
      onClick={onNavigate}
      title={t('appShell.versionTooltip')}
      data-mismatch={mismatch ? 'true' : undefined}
      className={`block truncate px-3 pb-2 font-mono text-xs transition-colors hover:text-text-primary focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-primary ${
        mismatch ? 'text-warning' : 'text-text-secondary'
      }`}
    >
      {versionLabel(WEB_BUILD)}
    </Link>
  );
};
