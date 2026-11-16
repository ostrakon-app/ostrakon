import { useState } from 'react';
import { useTranslation } from 'react-i18next';
import { useNavigate } from 'react-router-dom';
import { useLogin } from '../hooks/useAuth';
import { authErrorKey } from './authErrorKey';

export function useLoginViewModel() {
  const navigate = useNavigate();
  const { t } = useTranslation('common');
  const loginMutation = useLogin();

  const [osp, setOsp] = useState('');
  const [error, setError] = useState('');

  const handleLogin = async () => {
    setError('');

    const result = await loginMutation.mutateAsync(osp);

    if (!result.success && result.error) {
      setError(result.errorKind ? t(authErrorKey('login', result.errorKind)) : result.error);
    }
  };

  const goToRegister = () => {
    navigate('/auth/generate');
  };

  const goToLanding = () => {
    navigate('/');
  };

  return {
    osp,
    setOsp,
    error,
    handleLogin,
    goToRegister,
    goToLanding,
    isLoading: loginMutation.isPending,
    canSubmit: osp.trim().length > 0,
  };
}
