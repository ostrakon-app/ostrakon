import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query';
import { useEffect } from 'react';
import { useTranslation } from 'react-i18next';
import { useLocation, useNavigate, useSearchParams } from 'react-router-dom';
import { toast } from 'sonner';
import { DeleteAccountRequest } from '../../domain/entities/Account';
import { authRepository } from '../../infrastructure/repositories';
import { events, track } from '../../lib/umami';
import {
  loginUseCase,
  registerUseCase,
  logoutUseCase,
  changePasswordUseCase,
  deleteAccountUseCase,
  getMeUseCase,
  updateDisplayNameUseCase,
} from '../../shared/useCases/auth';
import { devicePendingPath } from '../../shared/utils/devicePending';
import { postAuthPath, safeRedirectPath } from '../../shared/utils/safeRedirect';
import { endSession, getSessionGeneration, markVoluntaryLogout, useAuthStore } from '../stores/authStore';

export function useLogin() {
  const navigate = useNavigate();
  const [searchParams] = useSearchParams();
  const startSession = useAuthStore((state) => state.startSession);
  const setAccount = useAuthStore((state) => state.setAccount);
  const login = loginUseCase(authRepository);

  return useMutation({
    mutationFn: ({ identifier, password }: { identifier: string; password: string }) =>
      login(identifier, password),
    onSuccess: async (result) => {
      if (result.success && result.accessToken && result.expiresIn) {
        startSession(result.accessToken, result.expiresIn);
        const generation = getSessionGeneration();

        // Fetch account info
        try {
          const getMe = getMeUseCase(authRepository);
          const account = await getMe();
          if (generation === getSessionGeneration()) setAccount(account);
        } catch {
          // Non-critical
        }
        track(events.login);
        navigate(devicePendingPath() ?? postAuthPath(searchParams.get('redirect')));
      }
    },
  });
}

export function useRegister() {
  const navigate = useNavigate();
  const [searchParams] = useSearchParams();
  const startSession = useAuthStore((state) => state.startSession);
  const setAccount = useAuthStore((state) => state.setAccount);
  const register = registerUseCase(authRepository);

  return useMutation({
    mutationFn: ({
      username,
      email,
      password,
    }: {
      username: string;
      email: string;
      password: string;
    }) => register(username, email, password),
    onSuccess: async (result) => {
      if (result.success && result.accessToken && result.expiresIn) {
        startSession(result.accessToken, result.expiresIn);
        const generation = getSessionGeneration();

        try {
          const getMe = getMeUseCase(authRepository);
          const account = await getMe();
          if (generation === getSessionGeneration()) setAccount(account);
        } catch {
          // Non-critical
        }
        track(events.signup);
        navigate(devicePendingPath() ?? postAuthPath(searchParams.get('redirect')));
      }
    },
  });
}

export function useLogout() {
  const navigate = useNavigate();
  const logoutFn = logoutUseCase(authRepository);

  return async () => {
    await logoutFn();
    track(events.logout);
    navigate('/auth/login');
  };
}

export function useChangePassword() {
  const changePassword = changePasswordUseCase(authRepository);

  return useMutation({
    mutationFn: ({
      currentPassword,
      newPassword,
    }: {
      currentPassword: string;
      newPassword: string;
    }) => changePassword(currentPassword, newPassword),
    onSuccess: (result) => {
      if (result.success) {
        // The server ended every session, this one included: no refetch, the
        // page signs out and the next requests would only 401. An in-flight 401
        // must not refresh nor report an expiry meanwhile.
        markVoluntaryLogout();
        track(events.passwordChange);
      }
    },
  });
}

export function useDeleteAccount() {
  const deleteAccount = deleteAccountUseCase(authRepository);

  return useMutation({
    mutationFn: (confirmation: DeleteAccountRequest) => deleteAccount(confirmation),
  });
}

export function useUpdateDisplayName() {
  const queryClient = useQueryClient();
  const setAccount = useAuthStore((state) => state.setAccount);
  const updateDisplayName = updateDisplayNameUseCase(authRepository);

  return useMutation({
    mutationFn: (displayName: string) => updateDisplayName(displayName),
    onSuccess: (account) => {
      setAccount(account);
      queryClient.invalidateQueries({ queryKey: ['me'] });
      // The members lists of the organizations show this name.
      queryClient.invalidateQueries({ queryKey: ['tenantMembers'] });
    },
  });
}

export function useMe() {
  const getMe = getMeUseCase(authRepository);
  const setAccount = useAuthStore((state) => state.setAccount);

  return useQuery({
    queryKey: ['me'],
    queryFn: async () => {
      const generation = getSessionGeneration();
      const account = await getMe();
      // A response from a previous identity must not overwrite the current profile.
      if (generation === getSessionGeneration()) setAccount(account);
      return account;
    },
    retry: false,
    staleTime: 5 * 60 * 1000, // 5 minutes
  });
}

// Auth listener for automatic logout on 401
export function useAuthListener() {
  const navigate = useNavigate();
  const { pathname } = useLocation();
  const { t } = useTranslation('common');

  useEffect(() => {
    const handleLogout = () => {
      toast.error(t('session.expired'));
      endSession();
      // On an invitation page, come back to it after logging in again.
      const back = safeRedirectPath(pathname);
      navigate(back ? `/auth/login?redirect=${encodeURIComponent(back)}` : '/auth/login');
    };

    window.addEventListener('auth:logout', handleLogout);
    return () => window.removeEventListener('auth:logout', handleLogout);
  }, [navigate, pathname, t]);
}
