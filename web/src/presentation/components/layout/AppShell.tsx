import {
  Activity,
  BookOpen,
  BookText,
  Building2,
  Check,
  ChevronsUpDown,
  Code2,
  Compass,
  ExternalLink,
  KeyRound,
  Layers,
  LayoutDashboard,
  LogOut,
  Menu,
  Moon,
  Plus,
  Search,
  Settings,
  Sun,
  X,
} from 'lucide-react';
import React, { useCallback, useEffect, useMemo, useRef, useState } from 'react';
import { useTranslation } from 'react-i18next';
import { useLocation, useNavigate } from 'react-router-dom';
import { resolveChartColor } from '@/shared/utils/chartColor';
import type { Account } from '../../../domain/entities/Account';
import { SSEConnectionState } from '../../../domain/entities/SSEEvent';
import { docsUrl } from '../../../shared/constants/project';
import { resolveWorkspaceId } from '../../../shared/workspace';
import { useLogout } from '../../hooks/useAuth';
import { useGroups } from '../../hooks/useGroups';
import { usePlansEnabled } from '../../hooks/usePlansEnabled';
import { usePublicTriggersEnabled } from '../../hooks/usePublicTriggersEnabled';
import { useTenantRoles, useTenants } from '../../hooks/useTenants';
import { useTriggers } from '../../hooks/useTriggers';
import { useAuthStore } from '../../stores/authStore';
import { useCommandPaletteStore } from '../../stores/commandPaletteStore';
import { useCreateTriggerModalStore } from '../../stores/createTriggerModalStore';
import { computeEventsPerMinute, reduceConnectionState, useSSEStatusStore } from '../../stores/sseStatusStore';
import { useThemeStore } from '../../stores/themeStore';
import { useUIStore } from '../../stores/uiStore';
import { ALL_WORKSPACE_ID, PERSONAL_WORKSPACE_ID, useWorkspaceStore } from '../../stores/workspaceStore';
import { CreateGroupModal } from '../features/CreateGroupModal';
import { Breadcrumbs } from '../ui/Breadcrumbs';
import { ErrorBoundary } from '../ui/ErrorBoundary';
import { Logo } from '../ui/Logo';
import { VersionBadge } from './VersionBadge';

interface AppShellProps {
  children: React.ReactNode;
}

interface NavItem {
  labelKey: string;
  path: string;
  icon: React.ReactNode;
  exact?: boolean;
}

const EXPLORE_PATH = '/explore';

const MAIN_NAV: NavItem[] = [
  { labelKey: 'nav.overview', path: '/dashboard', exact: true, icon: <LayoutDashboard className="size-4" /> },
  { labelKey: 'nav.events', path: '/events', exact: true, icon: <Activity className="size-4" /> },
  { labelKey: 'nav.explore', path: EXPLORE_PATH, exact: false, icon: <Compass className="size-4" /> },
  { labelKey: 'nav.organizations', path: '/orgs', exact: false, icon: <Building2 className="size-4" /> },
];

const DEVELOPER_NAV: NavItem[] = [
  { labelKey: 'nav.apiKeys', path: '/settings/api-keys', icon: <KeyRound className="size-4" /> },
  { labelKey: 'nav.playground', path: '/settings/playground', icon: <Code2 className="size-4" /> },
  { labelKey: 'nav.apiReference', path: '/docs', icon: <BookOpen className="size-4" /> },
];

const focusRing = 'focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-primary';

const isPathActive = (pathname: string, item: NavItem): boolean => {
  if (item.exact) return pathname === item.path;
  return pathname === item.path || pathname.startsWith(`${item.path}/`);
};

const planLabel = (plan: string | undefined): string => {
  const value = plan ?? 'free';
  return value.charAt(0).toUpperCase() + value.slice(1);
};

const accountLabel = (account: Account | null): string =>
  account?.displayName || account?.username || account?.id?.slice(0, 8) || '';

const accountInitial = (account: Account | null): string => {
  const source = account?.displayName || account?.username || account?.id;
  return (source?.slice(0, 2) ?? 'OS').toUpperCase();
};

// ---------------------------------------------------------------------------
// Live badge — mirrors the active SSE connection from the shared store.
// ---------------------------------------------------------------------------

const LiveBadge: React.FC = () => {
  const { t } = useTranslation('common');
  const connectionState = useSSEStatusStore((s) =>
    reduceConnectionState(Object.values(s.streams)),
  );
  // No stream open (a page without live data): nothing is down, so show nothing
  // rather than "Offline", which is reserved for a stream that failed or closed.
  const hasStream = useSSEStatusStore((s) => Object.keys(s.streams).length > 0);
  const eventTimestamps = useSSEStatusStore((s) => s.eventTimestamps);
  const [now, setNow] = useState(() => Date.now());

  // Tick once per second so the rate decays even when no events arrive.
  useEffect(() => {
    const id = window.setInterval(() => setNow(Date.now()), 1000);
    return () => window.clearInterval(id);
  }, []);

  const ratePerMinute = computeEventsPerMinute(eventTimestamps, now);

  if (!hasStream) return null;

  const isConnected = connectionState === SSEConnectionState.CONNECTED;
  const isBusy =
    connectionState === SSEConnectionState.CONNECTING ||
    connectionState === SSEConnectionState.RECONNECTING;

  const dotClass = isConnected
    ? 'bg-success'
    : isBusy
      ? 'bg-warning animate-pulse'
      : connectionState === SSEConnectionState.ERROR
        ? 'bg-error'
        : 'bg-text-muted';
  const labelKey = isConnected
    ? 'sse.connected'
    : isBusy
      ? connectionState === SSEConnectionState.CONNECTING
        ? 'sse.connecting'
        : 'sse.reconnecting'
      : connectionState === SSEConnectionState.ERROR
        ? 'sse.error'
        : 'sse.disconnected';
  const labelClass = isConnected
    ? 'text-success'
    : isBusy
      ? 'text-warning'
      : connectionState === SSEConnectionState.ERROR
        ? 'text-error'
        : 'text-text-secondary';
  const borderClass = isConnected
    ? 'border-success/40'
    : isBusy
      ? 'border-warning/40'
      : connectionState === SSEConnectionState.ERROR
        ? 'border-error/40'
        : 'border-border';

  return (
    <div
      title={t(labelKey)}
      className={`flex items-center gap-2 rounded-full border px-3 py-1.5 text-xs whitespace-nowrap ${borderClass}`}
    >
      <span className={`size-1.5 rounded-full ${dotClass}`} />
      <span className={`font-semibold ${labelClass}`}>{t(labelKey)}</span>
      {isConnected && (
        <span className="font-mono text-text-secondary">
          {t('appShell.eventsPerMinute', { count: ratePerMinute })}
        </span>
      )}
    </div>
  );
};

// ---------------------------------------------------------------------------
// Workspace switcher — All workspaces, personal workspace and organizations.
// ---------------------------------------------------------------------------

const WorkspaceSwitcher: React.FC<{ onNavigate?: () => void }> = ({ onNavigate }) => {
  const { t } = useTranslation(['common', 'organizations']);
  const navigate = useNavigate();
  const account = useAuthStore((s) => s.account);
  const { plansEnabled } = usePlansEnabled();
  const { data: tenants = [], isSuccess: tenantsLoaded } = useTenants();
  const roles = useTenantRoles();
  const activeWorkspaceId = useWorkspaceStore((s) => s.activeWorkspaceId);
  const chosen = useWorkspaceStore((s) => s.chosen);
  const setActiveWorkspace = useWorkspaceStore((s) => s.setActiveWorkspace);
  const applyDefaultWorkspace = useWorkspaceStore((s) => s.applyDefaultWorkspace);
  const [isOpen, setIsOpen] = useState(false);
  const ref = useRef<HTMLDivElement>(null);

  useEffect(() => {
    if (!isOpen) return;
    const handleClickOutside = (e: MouseEvent) => {
      if (ref.current && !ref.current.contains(e.target as Node)) setIsOpen(false);
    };
    const handleEscape = (e: KeyboardEvent) => {
      if (e.key === 'Escape') setIsOpen(false);
    };
    document.addEventListener('mousedown', handleClickOutside);
    document.addEventListener('keydown', handleEscape);
    return () => {
      document.removeEventListener('mousedown', handleClickOutside);
      document.removeEventListener('keydown', handleEscape);
    };
  }, [isOpen]);

  const workspaces = useMemo(
    () => [
      {
        id: ALL_WORKSPACE_ID,
        name: t('workspace.all'),
        sub: t('workspace.allSubtitle'),
        initial: null as string | null,
        color: null as string | null,
      },
      {
        id: PERSONAL_WORKSPACE_ID,
        name: t('workspace.personal'),
        sub: plansEnabled ? (account?.plan ?? 'free') : t('workspace.personalSubtitle'),
        initial: 'BC' as string | null,
        color: null as string | null,
      },
      ...tenants.map((tenant) => {
        const role = roles[tenant.id];
        return {
          id: tenant.id,
          name: tenant.name,
          sub: role ? t(`roles.${role}`, { ns: 'organizations' }) : plansEnabled ? tenant.plan : '',
          initial: (tenant.slug.slice(0, 2) || tenant.name.slice(0, 2)).toUpperCase() as string | null,
          color: tenant.color || null,
        };
      }),
    ],
    [account?.plan, plansEnabled, tenants, roles, t],
  );

  // Settle the workspace once the tenant list is known (resetting while it
  // loads would drop a valid selection on every reload): without a user choice
  // the default applies (All with an organization, Personal without), and a
  // stored organization that disappeared (left or deleted) falls back to it.
  useEffect(() => {
    if (!tenantsLoaded) return;
    const resolved = resolveWorkspaceId(
      activeWorkspaceId,
      chosen,
      tenants.map((tenant) => tenant.id),
    );
    if (resolved !== activeWorkspaceId) applyDefaultWorkspace(resolved);
  }, [activeWorkspaceId, chosen, applyDefaultWorkspace, tenants, tenantsLoaded]);

  // The settling above only runs once the tenant list is known. While it loads
  // or after it fails, an orphan id renders as the first (All) workspace rather
  // than a selected unknown one.
  const active = workspaces.find((w) => w.id === activeWorkspaceId) ?? workspaces[0];

  const select = (id: string) => {
    setActiveWorkspace(id);
    setIsOpen(false);
    onNavigate?.();
    // Navigate to the dashboard as the closest workspace view; the selection
    // itself is shared through the workspace store, so the dashboard filter
    // and the organization pages show it as current without a reload.
    navigate('/dashboard');
  };

  return (
    <div ref={ref} className="relative px-2 pt-2">
      <button
        onClick={() => setIsOpen((prev) => !prev)}
        aria-haspopup="listbox"
        aria-expanded={isOpen}
        className={`w-full flex items-center gap-2 rounded-md border border-border bg-background px-2 py-1.5 text-left transition-colors hover:border-border-strong ${focusRing}`}
      >
        {/* The workspace colour is user data (any hex), remapped to a chart token and drawn as a ring
            around a neutral tile: the initial keeps its theme foreground. */}
        <span
          className={`flex size-6 flex-none items-center justify-center rounded-sm font-mono text-xs font-semibold ${
            active.color ? 'bg-surface-hover text-text-primary' : 'bg-primary text-primary-fg'
          }`}
          style={active.color ? { boxShadow: `inset 0 0 0 2px ${resolveChartColor(active.color).cssVar}` } : undefined}
        >
          {active.initial ?? <Layers className="size-3.5" aria-hidden="true" />}
        </span>
        <span className="min-w-0 flex-1">
          <span className="block truncate text-sm font-semibold text-text-primary">{active.name}</span>
          <span className="block truncate text-xs text-text-secondary">{active.sub}</span>
        </span>
        <ChevronsUpDown className="size-3.5 flex-none text-text-secondary" />
      </button>

      {isOpen && (
        <div
          role="listbox"
          aria-label={t('workspace.switch')}
          className="absolute inset-x-2 top-full z-20 mt-1 flex flex-col gap-0.5 rounded-xl border border-border-strong bg-surface-elevated p-1"
        >
          {workspaces.map((workspace) => (
            <button
              key={workspace.id}
              role="option"
              aria-selected={workspace.id === active.id}
              onClick={() => select(workspace.id)}
              className={`flex items-center gap-2 rounded-sm px-2 py-1.5 text-left transition-colors hover:bg-surface-hover ${focusRing}`}
            >
              <span
                className="flex size-5 flex-none items-center justify-center rounded bg-surface-hover font-mono text-xs font-semibold text-text-secondary"
                style={workspace.color ? { boxShadow: `inset 0 0 0 2px ${resolveChartColor(workspace.color).cssVar}` } : undefined}
              >
                {workspace.initial ?? <Layers className="size-3" aria-hidden="true" />}
              </span>
              <span className="min-w-0 flex-1">
                <span className="block truncate text-sm text-text-primary">{workspace.name}</span>
                <span className="block truncate text-xs text-text-secondary">{workspace.sub}</span>
              </span>
              {workspace.id === active.id && <Check className="size-3.5 text-primary-text" />}
            </button>
          ))}
          <div className="my-0.5 h-px bg-border" />
          <button
            onClick={() => {
              setIsOpen(false);
              onNavigate?.();
              navigate('/orgs');
            }}
            className={`flex items-center gap-2 rounded-md px-2 py-1.5 text-left text-sm text-text-secondary transition-colors hover:bg-surface-hover ${focusRing}`}
          >
            <Building2 className="size-3.5" />
            {t('workspace.manageOrganizations')}
          </button>
        </div>
      )}
    </div>
  );
};

// ---------------------------------------------------------------------------
// Sidebar content — shared by the desktop rail and the mobile drawer.
// ---------------------------------------------------------------------------

const SidebarContent: React.FC<{ onNavigate?: () => void }> = ({ onNavigate }) => {
  const { t, i18n } = useTranslation('common');
  const navigate = useNavigate();
  const location = useLocation();
  const { data: groups = [] } = useGroups();
  const { data: triggers = [] } = useTriggers();
  const account = useAuthStore((s) => s.account);
  const { plansEnabled } = usePlansEnabled();
  const { publicTriggersEnabled } = usePublicTriggersEnabled();
  const logout = useLogout();
  const [isCreateGroupOpen, setIsCreateGroupOpen] = useState(false);

  const go = useCallback(
    (path: string) => {
      navigate(path);
      onNavigate?.();
    },
    [navigate, onNavigate],
  );

  const renderNavItem = (item: NavItem) => {
    const active = isPathActive(location.pathname, item);
    return (
      <button
        key={item.path}
        onClick={() => go(item.path)}
        aria-current={active ? 'page' : undefined}
        className={`w-full flex items-center gap-2.5 rounded-md px-2.5 py-1.5 text-sm font-medium transition-colors text-left ${
          active
            ? 'bg-primary/10 text-primary-text'
            : 'text-text-secondary hover:bg-surface-hover hover:text-text-primary'
        } ${focusRing}`}
      >
        <span className="flex-none">{item.icon}</span>
        {t(item.labelKey)}
      </button>
    );
  };

  // Plan utilization. There is no monthly-events endpoint yet, so this uses
  // the trigger quota (the only usage-vs-limit number the frontend has).
  const usagePct = useMemo(() => {
    const limits = account?.limits;
    if (!limits || limits.isUnlimited || !limits.maxTriggers) return 0;
    return Math.min(100, Math.round((triggers.length / limits.maxTriggers) * 100));
  }, [account?.limits, triggers.length]);

  return (
    <div className="flex h-full flex-col">
      {/* Logo */}
      <button
        onClick={() => go('/dashboard')}
        className={`flex h-14 items-center gap-2.5 border-b border-border px-4 text-left ${focusRing}`}
      >
        <Logo className="size-6 flex-none text-primary" aria-hidden />
        <span className="text-sm font-bold tracking-tight text-text-primary">{t('brand')}</span>
      </button>

      <WorkspaceSwitcher onNavigate={onNavigate} />

      <nav aria-label={t('a11y.mainNav')} className="flex-1 overflow-y-auto px-2 py-3">
        <div className="flex flex-col gap-0.5">{MAIN_NAV.filter((item) => publicTriggersEnabled || item.path !== EXPLORE_PATH).map(renderNavItem)}</div>

        <div className="mt-4 mb-1 flex items-center px-2.5">
          <span className="flex-1 text-xs font-semibold uppercase tracking-wider text-text-secondary">
            {t('nav.groups')}
          </span>
          <button
            onClick={() => setIsCreateGroupOpen(true)}
            aria-label={t('nav.newGroup')}
            title={t('nav.newGroup')}
            className={`rounded-sm p-0.5 text-text-secondary transition-colors hover:bg-surface-hover hover:text-text-primary ${focusRing}`}
          >
            <Plus className="size-3.5" />
          </button>
        </div>
        {groups.length > 0 ? (
          <div className="flex flex-col gap-0.5">
            {groups.map((group) => {
              const active = location.pathname === `/group/${group.id}`;
              return (
                <button
                  key={group.id}
                  onClick={() => go(`/group/${group.id}`)}
                  aria-current={active ? 'page' : undefined}
                  className={`w-full flex items-center gap-2.5 rounded-md px-2.5 py-1.5 text-sm font-medium transition-colors text-left ${
                    active
                      ? 'bg-primary/10 text-primary-text'
                      : 'text-text-secondary hover:bg-surface-hover hover:text-text-primary'
                  } ${focusRing}`}
                >
                  <span
                    className="size-2 flex-none rounded-sm"
                    style={{ backgroundColor: resolveChartColor(group.color).cssVar }}
                    aria-hidden="true"
                  />
                  <span className="flex-1 truncate">{group.name}</span>
                  <span className="font-mono text-xs text-text-secondary">{group.triggerCount}</span>
                </button>
              );
            })}
          </div>
        ) : (
          <button
            onClick={() => setIsCreateGroupOpen(true)}
            className={`w-full rounded-md px-2.5 py-1.5 text-left text-xs text-text-secondary transition-colors hover:bg-surface-hover ${focusRing}`}
          >
            {t('nav.noGroups')} · <span className="text-primary-text">{t('nav.createOne')}</span>
          </button>
        )}

        <div className="mt-4 mb-1 px-2.5 text-xs font-semibold uppercase tracking-wider text-text-secondary">
          {t('nav.developer')}
        </div>
        <div className="flex flex-col gap-0.5">
          {DEVELOPER_NAV.map(renderNavItem)}
          <a
            href={docsUrl(i18n.language)}
            target="_blank"
            rel="noopener noreferrer"
            onClick={onNavigate}
            className={`w-full flex items-center gap-2.5 rounded-md px-2.5 py-1.5 text-sm font-medium transition-colors text-left text-text-secondary hover:bg-surface-hover hover:text-text-primary ${focusRing}`}
          >
            <span className="flex-none"><BookText className="size-4" /></span>
            {t('nav.docs')}
            <ExternalLink className="ml-auto size-3.5" aria-hidden="true" />
          </a>
        </div>
      </nav>

      {/* Usage bar — plan utilization (triggers vs limit until a monthly-events API lands) */}
      {plansEnabled && (
        <div className="px-2 pb-2">
          <button
            onClick={() => go('/settings/plan')}
            className={`w-full flex flex-col gap-1.5 rounded-lg border border-border px-2.5 py-2 text-left transition-colors hover:border-border-strong ${focusRing}`}
          >
            <span className="flex items-center justify-between text-xs">
              <span className="text-text-secondary">
                {planLabel(account?.plan)} · {t('appShell.eventsThisMonth')}
              </span>
              <span className="font-mono text-text-secondary">{usagePct}%</span>
            </span>
            <span className="h-1 w-full overflow-hidden rounded-full bg-border">
              <span className="block h-full rounded-full bg-primary" style={{ width: `${usagePct}%` }} />
            </span>
          </button>
        </div>
      )}

      {/* Account footer */}
      <div className="flex items-center gap-2 border-t border-border px-3 py-2.5">
        <span className="flex size-7 flex-none items-center justify-center rounded-full border border-border bg-surface-hover text-xs font-bold font-mono text-text-primary">
          {accountInitial(account)}
        </span>
        <span className="min-w-0 flex-1 truncate font-mono text-xs text-text-secondary">
          {accountLabel(account)}
        </span>
        <button
          onClick={() => void logout()}
          aria-label={t('a11y.logout')}
          className={`rounded p-1.5 text-text-secondary transition-colors hover:bg-surface-hover hover:text-text-primary ${focusRing}`}
        >
          <LogOut className="size-4" />
        </button>
        <button
          onClick={() => go('/settings')}
          aria-label={t('a11y.settings')}
          className={`rounded p-1.5 text-text-secondary transition-colors hover:bg-surface-hover hover:text-text-primary ${focusRing}`}
        >
          <Settings className="size-4" />
        </button>
      </div>

      <VersionBadge onNavigate={onNavigate} />

      <CreateGroupModal
        isOpen={isCreateGroupOpen}
        onClose={() => setIsCreateGroupOpen(false)}
      />
    </div>
  );
};

// ---------------------------------------------------------------------------
// App shell
// ---------------------------------------------------------------------------

export const AppShell: React.FC<AppShellProps> = ({ children }) => {
  const { t } = useTranslation('common');
  const navigate = useNavigate();
  const location = useLocation();
  const themeId = useThemeStore((state) => state.themeId);
  const setTheme = useThemeStore((state) => state.setTheme);
  const openCreateTrigger = useCreateTriggerModalStore((s) => s.open);
  const openCommandPalette = useCommandPaletteStore((s) => s.open);
  const { isMobileMenuOpen, toggleMobileMenu, closeMobileMenu } = useUIStore();

  useEffect(() => {
    if (!isMobileMenuOpen) return;
    const handleEscape = (e: KeyboardEvent) => {
      if (e.key === 'Escape') closeMobileMenu();
    };
    document.addEventListener('keydown', handleEscape);
    return () => document.removeEventListener('keydown', handleEscape);
  }, [isMobileMenuOpen, closeMobileMenu]);

  const toggleTheme = () => setTheme(themeId === 'dark' ? 'light' : 'dark');
  const account = useAuthStore((s) => s.account);

  return (
    <div className="flex h-screen overflow-hidden bg-background">
      {/* Desktop sidebar */}
      <aside className="hidden w-60 flex-none flex-col border-r border-border bg-surface md:flex">
        <SidebarContent />
      </aside>

      {/* Mobile drawer */}
      {isMobileMenuOpen && (
        <div className="fixed inset-0 z-40 md:hidden">
          <button
            aria-label={t('a11y.closeMenu')}
            onClick={closeMobileMenu}
            className="absolute inset-0 bg-background/80"
          />
          <aside className="absolute inset-y-0 left-0 flex w-72 flex-col border-r border-border bg-surface">
            <button
              onClick={closeMobileMenu}
              aria-label={t('a11y.closeMenu')}
              className={`absolute right-2 top-2 rounded-sm p-1.5 text-text-secondary hover:bg-surface-hover hover:text-text-primary ${focusRing}`}
            >
              <X className="size-4" />
            </button>
            <SidebarContent onNavigate={closeMobileMenu} />
          </aside>
        </div>
      )}

      <div className="flex min-w-0 flex-1 flex-col overflow-hidden">
        {/* Topbar */}
        <header className="flex h-14 flex-none items-center gap-2 border-b border-border bg-surface px-3 md:gap-3 md:px-5">
          <button
            onClick={toggleMobileMenu}
            aria-label={t('a11y.openMenu')}
            className={`rounded-sm p-1.5 text-text-secondary hover:bg-surface-hover hover:text-text-primary md:hidden ${focusRing}`}
          >
            <Menu className="size-4" />
          </button>

          {/* Global search — opens the command palette */}
          <button
            onClick={openCommandPalette}
            className={`flex h-8 flex-1 items-center gap-2 rounded-md border border-border bg-background px-2.5 text-left transition-colors hover:border-border-strong md:max-w-[340px] ${focusRing}`}
          >
            <Search className="size-3.5 flex-none text-text-secondary" />
            <span className="flex-1 truncate text-sm text-text-secondary">{t('appShell.searchPlaceholder')}</span>
            <kbd className="hidden rounded border border-border px-1.5 font-mono text-xs text-text-secondary sm:inline">
              {t('appShell.commandK')}
            </kbd>
          </button>

          <div className="flex-1" />

          <LiveBadge />

          <button
            onClick={toggleTheme}
            aria-label={t('a11y.toggleTheme')}
            className={`flex size-8 items-center justify-center rounded-sm border border-border text-text-secondary transition-colors hover:bg-surface-hover hover:text-text-primary ${focusRing}`}
          >
            {themeId === 'dark' ? <Sun className="size-4" /> : <Moon className="size-4" />}
          </button>

          <button
            onClick={openCreateTrigger}
            className={`hidden items-center gap-1.5 rounded-md bg-primary px-3 py-1.5 text-sm font-semibold text-primary-fg transition-colors hover:bg-primary-hover sm:flex ${focusRing}`}
          >
            <Plus className="size-4" />
            {t('appShell.newTrigger')}
          </button>

          <button
            onClick={() => navigate('/settings/account')}
            aria-label={t('a11y.settings')}
            className={`flex size-8 flex-none items-center justify-center rounded-full border border-border bg-surface-hover text-xs font-bold font-mono text-text-primary transition-colors hover:bg-surface-hover/80 ${focusRing}`}
          >
            {accountInitial(account)}
          </button>
        </header>

        <main className="flex-1 overflow-y-auto">
          <div className="mx-auto w-full max-w-7xl px-4 py-4 md:px-6 md:py-6">
            {/* Page-level safety net: a throw here keeps the sidebar and topbar
                mounted, and the boundary remounts on navigation. */}
            <ErrorBoundary key={location.pathname}>
              <Breadcrumbs />
              {children}
            </ErrorBoundary>
          </div>
        </main>
      </div>
    </div>
  );
};
