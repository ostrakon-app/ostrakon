import React, { useEffect } from 'react';
import { HashRouter as Router, Routes, Route, Navigate, useLocation } from 'react-router-dom';
import { AppShell } from './presentation/components/layout/AppShell';
import { MarketingShell } from './presentation/components/layout/MarketingShell';
import { PrivateRoute } from './presentation/components/routing/PrivateRoute';
import { PublicRoute } from './presentation/components/routing/PublicRoute';
import { ToastProvider, ConfirmModal, CommandPalette, ErrorBoundary } from './presentation/components/ui';
import { useAuthListener } from './presentation/hooks/useAuth';
import {
  LandingPage,
  AuthPage,
  DashboardPage,
  EventsPage,
  TriggerDetailsPage,
  CreateTriggerModal,
  TriggerSettingsPage,
  GroupDetailsPage,
  GroupSettingsPage,
  ExplorePage,
  PublicTriggerDetailsPage,
  SettingsPage,
  CreateKeyPage,
  OrganizationsPage,
  OrganizationPage,
  AcceptInvitationPage,
  DocsPage,
} from './presentation/pages';
import { QueryProvider } from './presentation/providers/QueryProvider';
import { useAuthStore } from './presentation/stores/authStore';
import { useLanguageStore } from './presentation/stores/languageStore';
import { useThemeStore } from './presentation/stores/themeStore';

function AuthManager() {
  useAuthListener();
  return null;
}

// Route-level safety net: a throw that escapes the shell still leaves a way
// back. Remounting on `location.key` clears the fallback on every navigation.
function RouterErrorBoundary({ children }: { children: React.ReactNode }) {
  const location = useLocation();
  return <ErrorBoundary key={location.key}>{children}</ErrorBoundary>;
}

// Public pages that need AppShell for authenticated users, MarketingShell for guests
function PublicShell({ children }: { children: React.ReactNode }) {
  const accessToken = useAuthStore((state) => state.accessToken);
  const tokenExpiry = useAuthStore((state) => state.tokenExpiry);
  const isAuthenticated = !!accessToken && !!tokenExpiry && Date.now() < tokenExpiry;
  if (isAuthenticated) return <AppShell>{children}</AppShell>;
  return <MarketingShell>{children}</MarketingShell>;
}

function App() {
  const initializeTheme = useThemeStore((state) => state.initializeTheme);
  const initializeLanguage = useLanguageStore((state) => state.initializeLanguage);

  useEffect(() => {
    initializeTheme();
    initializeLanguage();
  }, [initializeTheme, initializeLanguage]);

  return (
    <QueryProvider>
      <Router>
        <AuthManager />
        <RouterErrorBoundary>
          <Routes>
            {/* Marketing / Public Routes */}
            <Route path="/" element={<MarketingShell><LandingPage /></MarketingShell>} />
            <Route path="/auth/login" element={<PublicRoute><AuthPage mode="login" /></PublicRoute>} />
            <Route path="/auth/generate" element={<PublicRoute><AuthPage mode="register" /></PublicRoute>} />

            {/* Public pages — AppShell for auth users, MarketingShell for guests */}
            <Route path="/explore" element={<PublicShell><ExplorePage /></PublicShell>} />
            <Route path="/explore/:id" element={<PublicShell><PublicTriggerDetailsPage /></PublicShell>} />
            <Route path="/docs/*" element={<PublicShell><DocsPage /></PublicShell>} />

            {/* Protected Routes with AppShell */}
            <Route path="/dashboard" element={<AppShell><PrivateRoute><DashboardPage /></PrivateRoute></AppShell>} />
            <Route path="/events" element={<AppShell><PrivateRoute><EventsPage /></PrivateRoute></AppShell>} />
            <Route path="/settings/*" element={<AppShell><PrivateRoute><SettingsPage /></PrivateRoute></AppShell>} />
            <Route path="/profile" element={<Navigate to="/settings/account" replace />} />
            <Route path="/trigger/:id" element={<AppShell><PrivateRoute><TriggerDetailsPage /></PrivateRoute></AppShell>} />
            <Route path="/trigger/:id/settings" element={<AppShell><PrivateRoute><TriggerSettingsPage /></PrivateRoute></AppShell>} />
            <Route path="/group/:id" element={<AppShell><PrivateRoute><GroupDetailsPage /></PrivateRoute></AppShell>} />
            <Route path="/group/:id/settings" element={<AppShell><PrivateRoute><GroupSettingsPage /></PrivateRoute></AppShell>} />

            {/* Organizations */}
            <Route path="/orgs" element={<AppShell><PrivateRoute><OrganizationsPage /></PrivateRoute></AppShell>} />
            <Route path="/orgs/:id" element={<AppShell><PrivateRoute><OrganizationPage /></PrivateRoute></AppShell>} />

            {/* Modal Routes */}
            <Route path="/create-key" element={<PrivateRoute><CreateKeyPage /></PrivateRoute>} />

            {/* Invitation Routes */}
            <Route path="/invitations/:token" element={<AcceptInvitationPage />} />
          </Routes>
        </RouterErrorBoundary>
        <CommandPalette />
      </Router>
      <ToastProvider />
      <ConfirmModal />
      <CreateTriggerModal />
    </QueryProvider>
  );
}

export default App;
