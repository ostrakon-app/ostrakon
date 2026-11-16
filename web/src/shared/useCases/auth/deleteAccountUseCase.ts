import { AuthRepository } from '@/domain/repositories/AuthRepository';
import type { HttpError } from '@/infrastructure/api/httpClient';
import { useAuthStore } from '@/presentation/stores/authStore';

export type DeleteAccountError = 'invalid_osp' | 'shared_tenant' | 'failed';

interface DeleteAccountResult {
  success: boolean;
  error?: DeleteAccountError;
}

// The API answers 202 once access is cut (the data purge continues in the
// background) and has already dropped the session, so only the local auth state
// is cleared. 403 = wrong OSP, 409 = the account owns a shared organization.
export const deleteAccountUseCase = (authRepository: AuthRepository) => {
  return async (osp: string): Promise<DeleteAccountResult> => {
    try {
      // Same trim as loginUseCase: a pasted OSP may carry surrounding whitespace.
      await authRepository.deleteAccount(osp.trim());
    } catch (error) {
      const { status } = error as HttpError;
      if (status === 403) return { success: false, error: 'invalid_osp' };
      if (status === 409) return { success: false, error: 'shared_tenant' };
      return { success: false, error: 'failed' };
    }

    useAuthStore.getState().logout();
    return { success: true };
  };
};
