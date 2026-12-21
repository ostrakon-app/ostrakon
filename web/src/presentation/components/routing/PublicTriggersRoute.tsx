import React from 'react';
import { useTranslation } from 'react-i18next';
import { usePublicTriggersEnabled } from '../../hooks/usePublicTriggersEnabled';
import { ErrorState } from '../ui/ErrorState';
import { Spinner } from '../ui/Spinner';

interface PublicTriggersRouteProps {
  children: React.ReactNode;
}

// Guards the /explore routes: an instance that disables public triggers serves
// no /public/*, so the pages must not mount (and fire requests that 404).
export const PublicTriggersRoute: React.FC<PublicTriggersRouteProps> = ({ children }) => {
  const { t } = useTranslation('common');
  const { publicTriggersEnabled, ready } = usePublicTriggersEnabled();

  if (!ready) {
    return (
      <div role="status" className="flex justify-center py-16 text-text-secondary">
        <Spinner />
      </div>
    );
  }
  if (!publicTriggersEnabled) {
    return (
      <ErrorState
        className="mx-auto my-16 max-w-xl"
        title={t('publicTriggersDisabled.title')}
        description={t('publicTriggersDisabled.description')}
      />
    );
  }
  return <>{children}</>;
};
