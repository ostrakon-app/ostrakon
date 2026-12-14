import { useMutation, useQuery } from '@tanstack/react-query';
import { authApi, type OidcReturn } from '../../infrastructure/api/authApi';
import { getSessionGeneration, useAuthStore } from '../stores/authStore';

// Reloads GET /auth/me into the store (linked identities, has_password).
export async function refreshAccount(): Promise<void> {
  const generation = getSessionGeneration();
  const account = await authApi.getMe();
  if (generation === getSessionGeneration()) useAuthStore.getState().setAccount(account);
}

// The providers do not change while the page is open.
export function useOidcProviders() {
  return useQuery({
    queryKey: ['oidcProviders'],
    queryFn: () => authApi.getOidcProviders(),
    staleTime: Infinity,
    retry: false,
  });
}

export function useOidcLink() {
  return useMutation({
    mutationFn: ({ id, password }: { id: string; password?: string }) =>
      authApi.startOidcLink(id, password),
  });
}

export function useOidcStepUp() {
  return useMutation({
    mutationFn: ({ id, returnTo }: { id: string; returnTo?: OidcReturn }) =>
      authApi.startOidcStepUp(id, returnTo),
  });
}

export function useOidcUnlink() {
  return useMutation({
    mutationFn: async ({ id, password }: { id: string; password?: string }) => {
      await authApi.unlinkOidc(id, password);
      await refreshAccount().catch(() => undefined);
    },
  });
}

export function useUpdateUsername() {
  const setAccount = useAuthStore((state) => state.setAccount);
  return useMutation({
    mutationFn: (username: string) => authApi.updateMe({ username }),
    onSuccess: (account) => setAccount(account),
  });
}
