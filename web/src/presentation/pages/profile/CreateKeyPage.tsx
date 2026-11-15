import React from 'react';
import { useNavigate } from 'react-router-dom';
import { CreateKeyModal } from '@/presentation/components/features/settings';

export const CreateKeyPage: React.FC = () => {
  const navigate = useNavigate();

  return <CreateKeyModal open onOpenChange={(next) => !next && navigate('/settings/api-keys')} />;
};
