import { useState } from 'react';
import { useNavigate } from 'react-router-dom';
import { useLogin } from '../hooks/useAuth';

export function useLoginViewModel() {
  const navigate = useNavigate();
  const loginMutation = useLogin();

  const [osp, setOsp] = useState('');
  const [error, setError] = useState('');

  const handleLogin = async () => {
    setError('');

    const result = await loginMutation.mutateAsync(osp);

    if (!result.success && result.error) {
      setError(result.error);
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
