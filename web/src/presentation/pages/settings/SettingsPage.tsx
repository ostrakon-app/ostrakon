import { X, Settings } from 'lucide-react';
import React, { useState } from 'react';
import { Routes, Route, Navigate } from 'react-router-dom';
import { SettingsSidebar } from '@/presentation/components/features/settings';
import { AboutPage } from './AboutPage';
import { AccountPage } from './AccountPage';
import { ApiKeysPage } from './ApiKeysPage';
import { AppearancePage } from './AppearancePage';
import { DangerZonePage } from './DangerZonePage';
import { DateFormatPage } from './DateFormatPage';
import { NotificationsPage } from './NotificationsPage';
import { PlanRoute } from './PlanRoute';
import { PlaygroundPage } from './PlaygroundPage';
import { SecurityPage } from './SecurityPage';

export const SettingsPage: React.FC = () => {
  const [isMobileSidebarOpen, setIsMobileSidebarOpen] = useState(false);

  return (
    <div className="flex flex-col md:flex-row md:items-start md:gap-[18px]">
        {/* Mobile sidebar toggle */}
        <button
          onClick={() => setIsMobileSidebarOpen(!isMobileSidebarOpen)}
          className="md:hidden fixed bottom-4 right-4 z-50 p-3 rounded-full bg-primary text-primary-fg"
        >
          {isMobileSidebarOpen ? <X className="w-5 h-5" /> : <Settings className="w-5 h-5" />}
        </button>

        {/* Sidebar - off-canvas on mobile, plain sticky nav on desktop */}
        <aside
          className={`
            fixed inset-y-0 left-0 z-40 w-64 overflow-y-auto
            border-r border-border bg-background px-3 pt-14
            transform transition-transform duration-200 ease-in-out
            md:sticky md:top-0 md:z-auto md:max-h-[calc(100vh-8rem)] md:w-[196px] md:flex-none
            md:translate-x-0 md:border-r-0 md:bg-transparent md:px-0 md:pt-0
            ${isMobileSidebarOpen ? 'translate-x-0' : '-translate-x-full md:translate-x-0'}
          `}
        >
          <SettingsSidebar onNavigate={() => setIsMobileSidebarOpen(false)} />
        </aside>

        {/* Mobile overlay */}
        {isMobileSidebarOpen && (
          <div
            className="md:hidden fixed inset-0 bg-black/50 z-30"
            onClick={() => setIsMobileSidebarOpen(false)}
          />
        )}

        {/* Main content - the AppShell main is the scroll container */}
        <main className="min-w-0 flex-1">
          <div className="max-w-[860px]">
            <Routes>
              <Route index element={<Navigate to="account" replace />} />
              <Route path="account" element={<AccountPage />} />
              <Route path="plan" element={<PlanRoute />} />
              <Route path="security" element={<SecurityPage />} />
              <Route path="notifications" element={<NotificationsPage />} />
              <Route path="api-keys" element={<ApiKeysPage />} />
              <Route path="playground" element={<PlaygroundPage />} />
              <Route path="appearance" element={<AppearancePage />} />
              <Route path="date-format" element={<DateFormatPage />} />
              <Route path="about" element={<AboutPage />} />
              <Route path="danger" element={<DangerZonePage />} />
            </Routes>
          </div>
        </main>
    </div>
  );
};
