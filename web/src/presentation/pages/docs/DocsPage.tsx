import { BookOpen, X } from 'lucide-react';
import React, { useEffect, useState } from 'react';
import { useTranslation } from 'react-i18next';
import { Route, Routes } from 'react-router-dom';
import { DocsSidebar } from '@/presentation/components/features/docs';
import { ApiReferencePage } from './ApiReferencePage';
import { DocPage } from './DocPage';
import { DocsOverview } from './DocsOverview';
import { SchemasPage } from './SchemasPage';

const DESKTOP_QUERY = '(min-width: 768px)';

const useIsDesktop = (): boolean => {
  const [isDesktop, setIsDesktop] = useState(() =>
    typeof window === 'undefined' || typeof window.matchMedia !== 'function'
      ? true
      : window.matchMedia(DESKTOP_QUERY).matches
  );

  useEffect(() => {
    if (typeof window.matchMedia !== 'function') return;

    const mediaQuery = window.matchMedia(DESKTOP_QUERY);
    const handleChange = (event: MediaQueryListEvent) => setIsDesktop(event.matches);

    mediaQuery.addEventListener('change', handleChange);
    return () => mediaQuery.removeEventListener('change', handleChange);
  }, []);

  return isDesktop;
};

// Docs markdown is bundled at build time from the repo docs/ folder; the API
// reference is still parsed from the static openapi.json. Only the user-facing
// guides and API reference are bundled: internal feature specs (docs/features/*)
// stay out of the public bundle.
export const DocsPage: React.FC = () => {
  const { t } = useTranslation('docs');
  const [isMobileSidebarOpen, setIsMobileSidebarOpen] = useState(false);
  const isDesktop = useIsDesktop();

  const closeSidebar = () => setIsMobileSidebarOpen(false);

  // Escape closes the mobile drawer.
  useEffect(() => {
    if (!isMobileSidebarOpen) return;

    const handleKeyDown = (event: KeyboardEvent) => {
      if (event.key === 'Escape') closeSidebar();
    };

    document.addEventListener('keydown', handleKeyDown);
    return () => document.removeEventListener('keydown', handleKeyDown);
  }, [isMobileSidebarOpen]);

  // Off-canvas drawer: keep its links out of the tab order while hidden.
  const sidebarHidden = !isDesktop && !isMobileSidebarOpen;

  return (
    <div className="flex min-h-full flex-col gap-6 md:flex-row md:gap-7">
      {/* Mobile sidebar toggle */}
      <button
        type="button"
        onClick={() => setIsMobileSidebarOpen((open) => !open)}
        aria-label={isMobileSidebarOpen ? t('sidebar.close') : t('sidebar.open')}
        aria-expanded={isMobileSidebarOpen}
        aria-controls="docs-sidebar"
        className="fixed bottom-4 right-4 z-50 flex size-11 items-center justify-center rounded-full border border-border bg-primary text-primary-fg transition-colors hover:bg-primary-hover focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-primary md:hidden"
      >
        {isMobileSidebarOpen ? <X className="size-5" /> : <BookOpen className="size-5" />}
      </button>

      {/* Mobile overlay */}
      {isMobileSidebarOpen && (
        <div
          className="fixed inset-0 z-30 bg-background/80 md:hidden"
          onClick={closeSidebar}
          aria-hidden="true"
        />
      )}

      {/* Sidebar */}
      <aside
        id="docs-sidebar"
        aria-hidden={sidebarHidden || undefined}
        inert={sidebarHidden}
        className={`fixed inset-y-0 left-0 z-40 w-64 overflow-y-auto border-r border-border bg-background px-3 pt-16 transition-transform md:sticky md:top-[var(--header-overlap)] md:z-auto md:max-h-[calc(100vh-var(--header-height)-var(--footer-height))] md:w-48 md:flex-none md:self-start md:translate-x-0 md:border-r-0 md:bg-transparent md:px-0 md:pt-0 ${
          isMobileSidebarOpen ? 'translate-x-0' : '-translate-x-full md:translate-x-0'
        }`}
      >
        <DocsSidebar onNavigate={closeSidebar} />
      </aside>

      {/* Content */}
      <main className="min-w-0 flex-1 pb-10">
        <div className="mx-auto w-full max-w-3xl">
          <Routes>
            <Route index element={<DocsOverview />} />
            <Route path="api-overview" element={<DocPage kind="api" />} />
            <Route path="api/:tag" element={<ApiReferencePage />} />
            <Route path="guides/:slug" element={<DocPage kind="guide" />} />
            <Route path="schemas" element={<SchemasPage />} />
          </Routes>
        </div>
      </main>
    </div>
  );
};
