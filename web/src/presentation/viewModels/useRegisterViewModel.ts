import { useState } from 'react';
import { useTranslation } from 'react-i18next';
import { useNavigate } from 'react-router-dom';
import { toast } from 'sonner';
import { useRegister } from '../hooks/useAuth';

export function useRegisterViewModel() {
  const navigate = useNavigate();
  const { t } = useTranslation('common');
  const registerMutation = useRegister();

  const [osp, setOsp] = useState<string | null>(null);
  const [accountId, setAccountId] = useState<string | null>(null);

  const handleGenerate = async () => {
    const result = await registerMutation.mutateAsync();

    if (result.success && result.osp) {
      setOsp(result.osp);
      setAccountId(result.accountId || null);
    }
  };

  const copyOsp = async () => {
    if (osp) {
      await navigator.clipboard.writeText(osp);
      toast.success(t('osp.copied'), {
        description: t('osp.saveWarning'),
      });
    }
  };

  const goToLogin = () => {
    navigate('/auth/login');
  };

  const goToLanding = () => {
    navigate('/');
  };

  return {
    osp,
    accountId,
    handleGenerate,
    copyOsp,
    goToLogin,
    goToLanding,
    isLoading: registerMutation.isPending,
    hasOsp: !!osp,
  };
}
