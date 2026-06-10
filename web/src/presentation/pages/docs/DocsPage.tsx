import { X, BookOpen } from 'lucide-react';
import React, { useState } from 'react';
import { Routes, Route } from 'react-router-dom';
import { DocsSidebar } from '@/presentation/components/features/docs';
import { ApiReferencePage } from './ApiReferencePage';
import { DocsOverview } from './DocsOverview';
import { GuidePage } from './GuidePage';
import { SchemasPage } from './SchemasPage';

export const DocsPage: React.FC = () => {
  const [isMobileSidebarOpen, setIsMobileSidebarOpen] = useState(false);

  return (
    <div className="flex h-full overflow-hidden">
        {/* Mobile sidebar toggle */}
        <button
          onClick={() => setIsMobileSidebarOpen(!isMobileSidebarOpen)}
          className="md:hidden fixed bottom-4 right-4 z-50 p-3 rounded-full bg-primary text-text-primary shadow-lg"
        >
          {isMobileSidebarOpen ? <X className="w-5 h-5" /> : <BookOpen className="w-5 h-5" />}
        </button>

        {/* Sidebar - fixed, scrollable independently */}
        <aside
          className={`
            fixed md:sticky md:top-0 inset-y-0 left-0 z-40
            transform transition-transform duration-200 ease-in-out
            md:transform-none
            ${isMobileSidebarOpen ? 'translate-x-0' : '-translate-x-full md:translate-x-0'}
            bg-background
            border-r border-border
            h-full
            pt-16 md:pt-0
            overflow-y-auto
            flex-shrink-0
          `}
        >
          <DocsSidebar onNavigate={() => setIsMobileSidebarOpen(false)} />
        </aside>

        {/* Mobile overlay */}
        {isMobileSidebarOpen && (
          <div
            className="md:hidden fixed inset-0 bg-black/50 z-30"
            onClick={() => setIsMobileSidebarOpen(false)}
          />
        )}

        {/* Main content - scrollable */}
        <main className="flex-1 overflow-y-auto min-h-0">
          <div className="max-w-4xl mx-auto p-6">
            <Routes>
              <Route index element={<DocsOverview />} />
              <Route path="api/:tag" element={<ApiReferencePage />} />
              <Route path="guides/:slug" element={<GuidePage />} />
              <Route path="schemas" element={<SchemasPage />} />
            </Routes>
          </div>
        </main>
    </div>
  );
};
