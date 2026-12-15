import { create } from 'zustand';
import { persist } from 'zustand/middleware';
import { migrateLegacyStorageKey } from '@/shared/utils/migrateStorageKey';
import { Account } from '../../domain/entities/Account';
import { API_CONFIG } from '../../shared/constants/config';
import { queryClient } from '../providers/queryClient';
import { ALL_WORKSPACE_ID, useWorkspaceStore } from './workspaceStore';

const AUTH_KEY = 'os-auth';
migrateLegacyStorageKey('bc-auth', AUTH_KEY);

interface AuthState {
  accessToken: string | null;
  tokenExpiry: number | null;
  account: Account | null;
  _hasHydrated: boolean;
  isRefreshing: boolean;

  setTokens: (accessToken: string, expiresIn: number) => void;
  // Login: opens a new session (new generation, empty cache) then stores the tokens.
  startSession: (accessToken: string, expiresIn: number) => void;
  setAccount: (account: Account) => void;
  logout: () => void;
  isTokenExpired: () => boolean;
  setHasHydrated: (value: boolean) => void;
  attemptRefresh: () => Promise<boolean>;
}

// Identity boundary. Bumped every time a session ends or a new one starts; every
// auth/profile operation captures it when it starts and drops its result if it
// changed, so a late response from the previous identity can never be written
// into the new one.
let sessionGeneration = 0;
export const getSessionGeneration = (): number => sessionGeneration;

// Set while the user logs out on purpose. The server drops the session before the
// local state is cleared, so a request still in flight can 401 in between: it must
// neither try a refresh (the cookie is gone, the API answers 400) nor report an
// expired session. Cleared by endSession and startSession.
let voluntaryLogout = false;
export const isVoluntaryLogout = (): boolean => voluntaryLogout;
export const markVoluntaryLogout = (): void => {
  voluntaryLogout = true;
};

// In-flight cookie refresh, shared by every caller (PrivateRoute, PublicShell,
// rehydration, the httpClient 401 interceptor) so concurrent attempts coalesce
// into a single request.
let refreshInFlight: Promise<boolean> | null = null;

// Upper bound for a /auth/refresh round-trip. The API rotates the refresh token
// and revokes the whole family on reuse, so a second request with the same
// cookie token is destructive — but only coalescing prevents that, and only a
// timeout prevents a hung backend from freezing the shell and every pending
// 401 request forever. 10s is far above the normal sub-second latency while
// still well under the access-token lifetime, so a slow-but-healthy API always
// finishes first.
export const REFRESH_TIMEOUT_MS = 10_000;

// Single exit point of a session (logout, 401/expiry, account deletion, failed
// refresh). Drops the auth state, cancels then purges every cached query (all
// of it is account-scoped) and resets the per-account workspace selection.
// Theme, language, date format and the other device preferences are kept.
// The access token going null also closes the SSE streams (useSSE gates on it).
export function endSession(): void {
  sessionGeneration++;
  voluntaryLogout = false;
  refreshInFlight = null;
  useAuthStore.setState({
    accessToken: null,
    tokenExpiry: null,
    account: null,
    isRefreshing: false,
  });
  void queryClient.cancelQueries();
  queryClient.clear();
  useWorkspaceStore.getState().applyDefaultWorkspace(ALL_WORKSPACE_ID);
}

export const useAuthStore = create<AuthState>()(
  persist(
    (set, get) => ({
      accessToken: null,
      tokenExpiry: null,
      account: null,
      _hasHydrated: false,
      isRefreshing: false,

      setHasHydrated: (value: boolean) => {
        set({ _hasHydrated: value });
      },

      setTokens: (accessToken: string, expiresIn: number) => {
        const expiry = Date.now() + expiresIn * 1000;
        set({
          accessToken,
          tokenExpiry: expiry,
          isRefreshing: false,
        });
      },

      startSession: (accessToken: string, expiresIn: number) => {
        sessionGeneration++;
        voluntaryLogout = false;
        refreshInFlight = null;
        void queryClient.cancelQueries();
        queryClient.clear();
        get().setTokens(accessToken, expiresIn);
      },

      setAccount: (account: Account) => {
        set({ account });
      },

      logout: () => {
        endSession();
      },

      isTokenExpired: () => {
        const state = get();
        if (!state.tokenExpiry) return true;
        // Consider expired if less than 1 minute remaining
        return Date.now() > state.tokenExpiry - 60000;
      },

      attemptRefresh: async () => {
        if (refreshInFlight) return refreshInFlight;

        const generation = sessionGeneration;
        const attempt: Promise<boolean> = (async () => {
          set({ isRefreshing: true });
          const controller = new AbortController();
          const timeout = setTimeout(() => controller.abort(), REFRESH_TIMEOUT_MS);
          try {
            const response = await fetch(`${API_CONFIG.BASE_URL}/auth/refresh`, {
              method: 'POST',
              headers: { 'Content-Type': 'application/json' },
              credentials: 'include',
              signal: controller.signal,
            });

            if (response.ok) {
              const data = await response.json();
              // The session ended or changed while we waited: write nothing.
              if (generation !== sessionGeneration) return false;
              get().setTokens(data.access_token, data.expires_in);
              // Notify SSE clients to reconnect with the new access token.
              window.dispatchEvent(new CustomEvent('auth:token-refreshed'));
              return true;
            }
          } catch {
            // Network failure or timeout — treated as a failed refresh.
          } finally {
            clearTimeout(timeout);
          }

          // A stale failure must not end the session of the new identity.
          if (generation !== sessionGeneration) return false;
          endSession();
          return false;
        })().finally(() => {
          // Only reset our own slot: a newer attempt may own it by now.
          if (refreshInFlight === attempt) refreshInFlight = null;
        });

        refreshInFlight = attempt;
        return attempt;
      },
    }),
    {
      name: AUTH_KEY,
      partialize: (state) => ({
        account: state.account,
      }),
      onRehydrateStorage: () => (state) => {
        if (state) {
          state._hasHydrated = true;
          // Auto-refresh: if account exists but no access token,
          // try cookie-based refresh to restore session
          if (state.account && !state.accessToken) {
            state.attemptRefresh();
          }
        }
      },
    }
  )
);
