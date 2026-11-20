import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query';
import { useEffect } from 'react';
import { useTranslation } from 'react-i18next';
import { useLocation, useNavigate, useSearchParams } from 'react-router-dom';
import { toast } from 'sonner';
import { authRepository } from '../../infrastructure/repositories';
import { events, track } from '../../lib/umami';
import {
  loginUseCase,
  registerUseCase,
  logoutUseCase,
  rotateOspUseCase,
  deleteAccountUseCase,
  getMeUseCase,
  updateDisplayNameUseCase,
} from '../../shared/useCases/auth';
import { postAuthPath, safeRedirectPath } from '../../shared/utils/safeRedirect';
import { endSession, getSessionGeneration, useAuthStore } from '../stores/authStore';

export function useLogin() {
  const navigate = useNavigate();
  const [searchParams] = useSearchParams();
  const startSession = useAuthStore((state) => state.startSession);
  const setAccount = useAuthStore((state) => state.setAccount);
  const login = loginUseCase(authRepository);

  return useMutation({
    mutationFn: (osp: string) => login(osp),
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
        navigate(postAuthPath(searchParams.get('redirect')));
      }
    },
  });
}

export function useRegister() {
  const register = registerUseCase(authRepository);

  return useMutation({
    mutationFn: () => register(),
    onSuccess: () => {
      track(events.signup);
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

export function useRotateOsp() {
  const rotate = rotateOspUseCase(authRepository);

  return useMutation({
    mutationFn: () => rotate(),
    onSuccess: () => {
      track(events.ospRotate);
    },
  });
}

export function useDeleteAccount() {
  const deleteAccount = deleteAccountUseCase(authRepository);

  return useMutation({
    mutationFn: (osp: string) => deleteAccount(osp),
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
