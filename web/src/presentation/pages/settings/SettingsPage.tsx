import { X, Settings } from 'lucide-react';
import React, { useState } from 'react';
import { Routes, Route, Navigate } from 'react-router-dom';
import { SettingsSidebar } from '@/presentation/components/features/settings';
import { AccountPage } from './AccountPage';
import { ApiKeysPage } from './ApiKeysPage';
import { AppearancePage } from './AppearancePage';
import { DangerZonePage } from './DangerZonePage';
import { DateFormatPage } from './DateFormatPage';
import { NotificationsPage } from './NotificationsPage';
import { PlanPage } from './PlanPage';
import { PlaygroundPage } from './PlaygroundPage';
import { SecurityPage } from './SecurityPage';

export const SettingsPage: React.FC = () => {
  const [isMobileSidebarOpen, setIsMobileSidebarOpen] = useState(false);

  return (
    <div className="flex h-full overflow-hidden">
        {/* Mobile sidebar toggle */}
        <button
          onClick={() => setIsMobileSidebarOpen(!isMobileSidebarOpen)}
          className="md:hidden fixed bottom-4 right-4 z-50 p-3 rounded-full bg-primary text-text-primary shadow-lg"
        >
          {isMobileSidebarOpen ? <X className="w-5 h-5" /> : <Settings className="w-5 h-5" />}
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
          <SettingsSidebar onNavigate={() => setIsMobileSidebarOpen(false)} />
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
              <Route index element={<Navigate to="account" replace />} />
              <Route path="account" element={<AccountPage />} />
              <Route path="plan" element={<PlanPage />} />
              <Route path="security" element={<SecurityPage />} />
              <Route path="notifications" element={<NotificationsPage />} />
              <Route path="api-keys" element={<ApiKeysPage />} />
              <Route path="playground" element={<PlaygroundPage />} />
              <Route path="appearance" element={<AppearancePage />} />
              <Route path="date-format" element={<DateFormatPage />} />
              <Route path="danger" element={<DangerZonePage />} />
            </Routes>
          </div>
        </main>
    </div>
  );
};
