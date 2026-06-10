import { create } from 'zustand';
import { persist } from 'zustand/middleware';
import { Account } from '../../domain/entities/Account';
import { API_CONFIG } from '../../shared/constants/config';

interface AuthState {
  accessToken: string | null;
  tokenExpiry: number | null;
  account: Account | null;
  isAuthenticated: boolean;
  _hasHydrated: boolean;
  isRefreshing: boolean;

  setTokens: (accessToken: string, expiresIn: number) => void;
  setAccount: (account: Account) => void;
  logout: () => void;
  hydrate: () => void;
  isTokenExpired: () => boolean;
  setHasHydrated: (value: boolean) => void;
  attemptRefresh: () => Promise<boolean>;
}

export const useAuthStore = create<AuthState>()(
  persist(
    (set, get) => ({
      accessToken: null,
      tokenExpiry: null,
      account: null,
      isAuthenticated: false,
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
          isAuthenticated: true,
          isRefreshing: false,
        });
      },

      setAccount: (account: Account) => {
        set({ account });
      },

      logout: () => {
        set({
          accessToken: null,
          tokenExpiry: null,
          account: null,
          isAuthenticated: false,
          isRefreshing: false,
        });
      },

      hydrate: () => {
        const state = get();
        const isExpired = state.tokenExpiry ? Date.now() > state.tokenExpiry : true;
        set({ isAuthenticated: !!state.accessToken && !isExpired });
      },

      isTokenExpired: () => {
        const state = get();
        if (!state.tokenExpiry) return true;
        // Consider expired if less than 1 minute remaining
        return Date.now() > state.tokenExpiry - 60000;
      },

      attemptRefresh: async () => {
        set({ isRefreshing: true });
        try {
          const response = await fetch(`${API_CONFIG.BASE_URL}/auth/refresh`, {
            method: 'POST',
            headers: { 'Content-Type': 'application/json' },
            credentials: 'include',
          });

          if (response.ok) {
            const data = await response.json();
            get().setTokens(data.access_token, data.expires_in);
            return true;
          }
        } catch {
          // Refresh failed
        }

        get().logout();
        return false;
      },
    }),
    {
      name: 'bc-auth',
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
