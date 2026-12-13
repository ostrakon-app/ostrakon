import { DeleteAccountRequest } from '@/domain/entities/Account';
import { AuthRepository } from '@/domain/repositories/AuthRepository';
import type { HttpError } from '@/infrastructure/api/httpClient';
import { endSession } from '@/presentation/stores/authStore';

export type DeleteAccountError = 'invalid_credentials' | 'stepup_required' | 'shared_tenant' | 'failed';

interface DeleteAccountResult {
  success: boolean;
  error?: DeleteAccountError;
}

// The API answers 202 once access is cut (the data purge continues in the
// background) and has already dropped the session, so only the local session
// is ended. 403 = wrong password / username confirmation, or stepup_required
// (an account without a password confirms at a linked provider first), 409 =
// the account owns a shared organization.
export const deleteAccountUseCase = (authRepository: AuthRepository) => {
  return async (confirmation: DeleteAccountRequest): Promise<DeleteAccountResult> => {
    const payload: DeleteAccountRequest =
      confirmation.confirmUsername !== undefined
        ? { confirmUsername: confirmation.confirmUsername.trim() }
        : { password: confirmation.password };

    try {
      await authRepository.deleteAccount(payload);
    } catch (error) {
      const { status, data } = error as HttpError;
      if (status === 403 && data?.error === 'stepup_required') {
        return { success: false, error: 'stepup_required' };
      }
      if (status === 403) return { success: false, error: 'invalid_credentials' };
      if (status === 409) return { success: false, error: 'shared_tenant' };
      return { success: false, error: 'failed' };
    }

    endSession();
    return { success: true };
  };
};
