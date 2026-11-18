import React, { lazy, Suspense, useEffect, useState } from 'react';
import { HashRouter as Router, Routes, Route, Navigate, useLocation } from 'react-router-dom';
import { AppShell } from './presentation/components/layout/AppShell';
import { MarketingShell } from './presentation/components/layout/MarketingShell';
import { PublicShell } from './presentation/components/layout/PublicShell';
import { PrivateRoute } from './presentation/components/routing/PrivateRoute';
import { PublicRoute } from './presentation/components/routing/PublicRoute';
import { ToastProvider, ConfirmModal, CommandPalette, ErrorBoundary, Spinner } from './presentation/components/ui';
import { useAuthListener } from './presentation/hooks/useAuth';
import { QueryProvider } from './presentation/providers/QueryProvider';
import { useCreateTriggerModalStore } from './presentation/stores/createTriggerModalStore';
import { useLanguageStore } from './presentation/stores/languageStore';
import { useThemeStore } from './presentation/stores/themeStore';

// Routes are split per page folder so the first screen only downloads what it
// renders (map and chart libraries ride along with the pages that use them).
const LandingPage = lazy(() => import('./presentation/pages/LandingPage').then((m) => ({ default: m.LandingPage })));
const AuthPage = lazy(() => import('./presentation/pages/auth').then((m) => ({ default: m.AuthPage })));
const DashboardPage = lazy(() => import('./presentation/pages/dashboard').then((m) => ({ default: m.DashboardPage })));
const EventsPage = lazy(() => import('./presentation/pages/events').then((m) => ({ default: m.EventsPage })));
const TriggerDetailsPage = lazy(() => import('./presentation/pages/triggers').then((m) => ({ default: m.TriggerDetailsPage })));
const TriggerSettingsPage = lazy(() => import('./presentation/pages/triggers').then((m) => ({ default: m.TriggerSettingsPage })));
const loadCreateTriggerModal = () =>
  lazy(() => import('./presentation/pages/triggers').then((m) => ({ default: m.CreateTriggerModal })));
let CreateTriggerModal = loadCreateTriggerModal();
const GroupDetailsPage = lazy(() => import('./presentation/pages/groups').then((m) => ({ default: m.GroupDetailsPage })));
const GroupSettingsPage = lazy(() => import('./presentation/pages/groups').then((m) => ({ default: m.GroupSettingsPage })));
const ExplorePage = lazy(() => import('./presentation/pages/explore').then((m) => ({ default: m.ExplorePage })));
const PublicTriggerDetailsPage = lazy(() => import('./presentation/pages/explore').then((m) => ({ default: m.PublicTriggerDetailsPage })));
const SettingsPage = lazy(() => import('./presentation/pages/settings').then((m) => ({ default: m.SettingsPage })));
const CreateKeyPage = lazy(() => import('./presentation/pages/profile').then((m) => ({ default: m.CreateKeyPage })));
const OrganizationsPage = lazy(() => import('./presentation/pages/organizations').then((m) => ({ default: m.OrganizationsPage })));
const OrganizationPage = lazy(() => import('./presentation/pages/organizations').then((m) => ({ default: m.OrganizationPage })));
const AcceptInvitationPage = lazy(() => import('./presentation/pages/invitations').then((m) => ({ default: m.AcceptInvitationPage })));
const DocsPage = lazy(() => import('./presentation/pages/docs').then((m) => ({ default: m.DocsPage })));

const RouteFallback: React.FC = () => (
  <div role="status" className="flex justify-center py-16 text-text-muted">
    <Spinner />
  </div>
);

const Lazy: React.FC<{ children: React.ReactNode }> = ({ children }) => (
  <Suspense fallback={<RouteFallback />}>{children}</Suspense>
);

// A failed chunk fetch (e.g. app left open across a deploy) must not unmount the
// app: drop the modal, re-create the lazy component (a rejected one stays
// rejected) and let the next click retry. It sits outside <Router>, so no <Link>.
class ModalChunkBoundary extends React.Component<
  { onFail: () => void; children: React.ReactNode },
  { failed: boolean }
> {
  state = { failed: false };

  static getDerivedStateFromError() {
    return { failed: true };
  }

  componentDidCatch() {
    CreateTriggerModal = loadCreateTriggerModal();
    this.props.onFail();
  }

  render() {
    return this.state.failed ? null : this.props.children;
  }
}

// The create-trigger modal is only fetched the first time it is opened.
const LazyCreateTriggerModal: React.FC = () => {
  const isOpen = useCreateTriggerModalStore((state) => state.isOpen);
  const close = useCreateTriggerModalStore((state) => state.close);
  const [requested, setRequested] = useState(isOpen);
  const [attempt, setAttempt] = useState(0);
  if (isOpen && !requested) setRequested(true);
  if (!requested) return null;
  return (
    <ModalChunkBoundary
      key={attempt}
      onFail={() => {
        close();
        setRequested(false);
        setAttempt((n) => n + 1);
      }}
    >
      <Suspense fallback={null}>
        <CreateTriggerModal />
      </Suspense>
    </ModalChunkBoundary>
  );
};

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
            <Route path="/" element={<MarketingShell><Lazy><LandingPage /></Lazy></MarketingShell>} />
            <Route path="/auth/login" element={<PublicRoute><Lazy><AuthPage mode="login" /></Lazy></PublicRoute>} />
            <Route path="/auth/generate" element={<PublicRoute><Lazy><AuthPage mode="register" /></Lazy></PublicRoute>} />

            {/* Public pages — AppShell for auth users, MarketingShell for guests */}
            <Route path="/explore" element={<PublicShell><Lazy><ExplorePage /></Lazy></PublicShell>} />
            <Route path="/explore/:id" element={<PublicShell><Lazy><PublicTriggerDetailsPage /></Lazy></PublicShell>} />
            <Route path="/docs/*" element={<PublicShell><Lazy><DocsPage /></Lazy></PublicShell>} />

            {/* Protected Routes with AppShell */}
            <Route path="/dashboard" element={<AppShell><PrivateRoute><Lazy><DashboardPage /></Lazy></PrivateRoute></AppShell>} />
            <Route path="/events" element={<AppShell><PrivateRoute><Lazy><EventsPage /></Lazy></PrivateRoute></AppShell>} />
            <Route path="/settings/*" element={<AppShell><PrivateRoute><Lazy><SettingsPage /></Lazy></PrivateRoute></AppShell>} />
            <Route path="/profile" element={<Navigate to="/settings/account" replace />} />
            <Route path="/trigger/:id" element={<AppShell><PrivateRoute><Lazy><TriggerDetailsPage /></Lazy></PrivateRoute></AppShell>} />
            <Route path="/trigger/:id/settings" element={<AppShell><PrivateRoute><Lazy><TriggerSettingsPage /></Lazy></PrivateRoute></AppShell>} />
            <Route path="/group/:id" element={<AppShell><PrivateRoute><Lazy><GroupDetailsPage /></Lazy></PrivateRoute></AppShell>} />
            <Route path="/group/:id/settings" element={<AppShell><PrivateRoute><Lazy><GroupSettingsPage /></Lazy></PrivateRoute></AppShell>} />

            {/* Organizations */}
            <Route path="/orgs" element={<AppShell><PrivateRoute><Lazy><OrganizationsPage /></Lazy></PrivateRoute></AppShell>} />
            <Route path="/orgs/:id" element={<AppShell><PrivateRoute><Lazy><OrganizationPage /></Lazy></PrivateRoute></AppShell>} />

            {/* Modal Routes */}
            <Route path="/create-key" element={<PrivateRoute><Lazy><CreateKeyPage /></Lazy></PrivateRoute>} />

            {/* Invitation Routes */}
            <Route path="/invitations/:token" element={<Lazy><AcceptInvitationPage /></Lazy>} />
          </Routes>
        </RouterErrorBoundary>
        <CommandPalette />
      </Router>
      <ToastProvider />
      <ConfirmModal />
      <LazyCreateTriggerModal />
    </QueryProvider>
  );
}

export default App;
