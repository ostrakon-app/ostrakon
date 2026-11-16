import React from 'react';
import { useTranslation } from 'react-i18next';
import type { CreateWorkspaceOption } from '../../hooks/useCreateWorkspace';
import { Select } from '../ui/Select';

interface WorkspaceFieldProps {
  value: string;
  onChange: (value: string) => void;
  options: CreateWorkspaceOption[];
}

// Workspace picker shared by the trigger and group create forms.
export const WorkspaceField: React.FC<WorkspaceFieldProps> = ({ value, onChange, options }) => {
  const { t } = useTranslation('common');

  return (
    <div className="flex flex-col gap-1.5">
      <span className="text-sm font-medium text-text-primary">{t('workspace.field')}</span>
      <Select
        value={value}
        onChange={onChange}
        options={options}
        aria-label={t('workspace.field')}
        className="w-full"
      />
    </div>
  );
};
