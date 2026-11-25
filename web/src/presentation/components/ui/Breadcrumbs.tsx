import React from 'react';
import { useTranslation } from 'react-i18next';
import { useNavigate } from 'react-router-dom';
import { useBreadcrumbs } from '../../hooks/useBreadcrumbs';

export const Breadcrumbs: React.FC = () => {
  const { t } = useTranslation('common');
  const items = useBreadcrumbs().filter((item) => item.label);
  const navigate = useNavigate();

  if (items.length === 0) return null;

  return (
    <nav
      aria-label={t('a11y.breadcrumb')}
      className="mb-4 flex items-center gap-1.5 text-xs font-sans text-text-secondary"
    >
      {items.map((item, index) => {
        const isLast = index === items.length - 1;
        return (
          <React.Fragment key={`${item.label}-${index}`}>
            {index > 0 && <span aria-hidden="true">/</span>}
            {item.path && !isLast ? (
              <button
                onClick={() => item.path && navigate(item.path)}
                className="hover:text-text-primary transition-colors whitespace-nowrap"
              >
                {item.label}
              </button>
            ) : (
              <span
                aria-current={isLast ? 'page' : undefined}
                className="text-text-primary whitespace-nowrap"
              >
                {item.label}
              </span>
            )}
          </React.Fragment>
        );
      })}
    </nav>
  );
};
