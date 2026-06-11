import { ChevronRight } from 'lucide-react';
import React from 'react';
import { useNavigate } from 'react-router-dom';
import { useBreadcrumbStore } from '../../stores/breadcrumbStore';

export const Breadcrumbs: React.FC = () => {
  const items = useBreadcrumbStore((state) => state.items);
  const navigate = useNavigate();

  if (items.length === 0) return null;

  return (
    <nav className="flex items-center gap-1.5 text-sm font-sans text-text-muted">
      {items.map((item, index) => {
        const isLast = index === items.length - 1;
        return (
          <React.Fragment key={item.label}>
            {index > 0 && <ChevronRight className="w-3.5 h-3.5 shrink-0" />}
            {item.path && !isLast ? (
              <button
                onClick={() => item.path && navigate(item.path)}
                className="hover:text-text-primary transition-colors whitespace-nowrap"
              >
                {item.label}
              </button>
            ) : (
              <span className="text-text-secondary whitespace-nowrap">{item.label}</span>
            )}
          </React.Fragment>
        );
      })}
    </nav>
  );
};
