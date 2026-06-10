import { AuthRepository } from '@/domain/repositories/AuthRepository';

interface RotateResult {
  success: boolean;
  osp?: string;
  error?: string;
}

export const rotateOspUseCase = (authRepository: AuthRepository) => {
  return async (): Promise<RotateResult> => {
    try {
      const response = await authRepository.rotate();
      return {
        success: true,
        osp: response.osp,
      };
    } catch {
      return { success: false, error: 'Failed to rotate OSP.' };
    }
  };
};
