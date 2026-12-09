import { useState } from 'react';
import { useTranslation } from 'react-i18next';
import { useNavigate } from 'react-router-dom';
import { useLogin } from '../hooks/useAuth';
import { authErrorKey } from './authErrorKey';

export function useLoginViewModel() {
  const navigate = useNavigate();
  const { t } = useTranslation('common');
  const loginMutation = useLogin();

  const [identifier, setIdentifier] = useState('');
  const [password, setPassword] = useState('');
  const [error, setError] = useState('');

  const handleLogin = async () => {
    setError('');

    const result = await loginMutation.mutateAsync({ identifier, password });

    if (!result.success && result.error) {
      setError(result.errorKind ? t(authErrorKey('login', result.errorKind)) : result.error);
    }
  };

  const goToRegister = () => {
    navigate('/auth/register');
  };

  const goToLanding = () => {
    navigate('/');
  };

  return {
    identifier,
    setIdentifier,
    password,
    setPassword,
    error,
    handleLogin,
    goToRegister,
    goToLanding,
    isLoading: loginMutation.isPending,
    canSubmit: identifier.trim().length > 0 && password.length > 0,
  };
}
