import { CheckCircle2, Copy, X } from 'lucide-react';
import React, { useState, useMemo } from 'react';
import { useTranslation } from 'react-i18next';
import { useNavigate } from 'react-router-dom';
import {
  API_KEY_PERMISSIONS,
  DEFAULT_API_KEY_PERMISSIONS,
  DEFAULT_GROUP_PERMISSIONS,
  GROUP_PERMISSIONS,
  ApiKeyResource,
  PermissionOption,
} from '../../../shared/constants/permissions';
import { Button } from '../../components/ui/Button';
import { useCreateApiKey } from '../../hooks/useApiKeys';
import { useTriggers } from '../../hooks/useTriggers';

type ScopeMode = 'global' | 'per-trigger';

export const CreateKeyPage: React.FC = () => {
  const navigate = useNavigate();
  const { t } = useTranslation('settings');
  const { mutate: createApiKey, isPending, data: createdKey } = useCreateApiKey();
  const { data: triggers, isLoading: isLoadingTriggers } = useTriggers();

  const [keyName, setKeyName] = useState('');
  const [showCreatedKey, setShowCreatedKey] = useState(false);
  const [resource, setResource] = useState<ApiKeyResource>('trigger');
  const [scopeMode, setScopeMode] = useState<ScopeMode>('global');
  const [selectedPermissions, setSelectedPermissions] = useState<string[]>(DEFAULT_API_KEY_PERMISSIONS);
  const [selectedTriggerIds, setSelectedTriggerIds] = useState<string[]>([]);

  const activePermissions: PermissionOption[] = resource === 'group' ? GROUP_PERMISSIONS : API_KEY_PERMISSIONS;

  const handleResourceChange = (next: ApiKeyResource) => {
    if (next === resource) return;
    setResource(next);
    setSelectedPermissions(next === 'group' ? DEFAULT_GROUP_PERMISSIONS : DEFAULT_API_KEY_PERMISSIONS);
    setScopeMode('global');
    setSelectedTriggerIds([]);
  };

  // Generate scopes based on resource, mode, permissions, and selected triggers
  const generatedScopes = useMemo(() => {
    if (resource === 'group') {
      return selectedPermissions.map((perm) => `group:${perm}:*`);
    }
    if (scopeMode === 'global') {
      return selectedPermissions.map((perm) => `trigger:${perm}:*`);
    } else {
      // Per-trigger mode: generate scopes for each selected trigger
      const scopes: string[] = [];
      selectedTriggerIds.forEach((triggerId) => {
        selectedPermissions.forEach((perm) => {
          scopes.push(`trigger:${perm}:${triggerId}`);
        });
      });
      return scopes;
    }
  }, [resource, scopeMode, selectedPermissions, selectedTriggerIds]);

  const handlePermissionToggle = (permission: string) => {
    setSelectedPermissions((prev) =>
      prev.includes(permission)
        ? prev.filter((p) => p !== permission)
        : [...prev, permission]
    );
  };

  const handleTriggerToggle = (triggerId: string) => {
    setSelectedTriggerIds((prev) =>
      prev.includes(triggerId)
        ? prev.filter((id) => id !== triggerId)
        : [...prev, triggerId]
    );
  };

  const canSubmit = useMemo(() => {
    if (!keyName.trim()) return false;
    if (selectedPermissions.length === 0) return false;
    if (resource === 'trigger' && scopeMode === 'per-trigger' && selectedTriggerIds.length === 0) return false;
    return true;
  }, [keyName, selectedPermissions, resource, scopeMode, selectedTriggerIds]);

  const handleCreate = () => {
    if (!canSubmit) return;

    createApiKey(
      { name: keyName, scopes: generatedScopes },
      {
        onSuccess: () => {
          setShowCreatedKey(true);
        },
      }
    );
  };

  const handleClose = () => {
    navigate('/settings/api-keys');
  };

  const handleCopyKey = () => {
    if (createdKey?.key) {
      navigator.clipboard.writeText(createdKey.key);
    }
  };

  // Show the created key modal
  if (showCreatedKey && createdKey) {
    return (
      <div className="fixed inset-0 z-50 flex flex-col justify-end sm:justify-center bg-black/80 backdrop-blur-sm p-0 sm:p-4">
        <div className="flex flex-col w-full sm:max-w-lg mx-auto bg-surface rounded-t-xl sm:rounded-xl border border-border overflow-hidden max-h-[95vh]">
          {/* Header */}
          <div className="flex items-center justify-center p-4 border-b border-border">
            <h2 className="text-text-primary text-lg font-bold leading-tight">{t('apiKeys.create.created.title')}</h2>
          </div>

          {/* Content */}
          <div className="flex-1 overflow-y-auto p-6 space-y-4">
            <div className="flex items-center justify-center size-16 mx-auto rounded-full bg-success/10 text-success">
              <CheckCircle2 className="w-8 h-8" />
            </div>

            <div className="text-center">
              <p className="text-text-primary font-semibold mb-1">{createdKey.name}</p>
              <p className="text-text-secondary text-sm">
                {t('apiKeys.create.created.copyWarning')}
              </p>
            </div>

            <div className="relative">
              <div className="flex items-center gap-2 bg-background rounded-lg p-3 font-mono text-sm text-text-secondary break-all">
                {createdKey.key}
              </div>
              <button
                onClick={handleCopyKey}
                className="absolute top-2 right-2 p-1.5 rounded-md bg-surface-hover hover:bg-surface text-text-secondary"
              >
                <Copy className="w-4 h-4" />
              </button>
            </div>

            <div className="bg-warning/10 border border-warning/20 rounded-lg p-3">
              <p className="text-warning text-xs">
                <span className="font-bold">{t('apiKeys.create.created.warningTitle')}</span> {t('apiKeys.create.created.warningMessage')}
              </p>
            </div>
          </div>

          {/* Footer */}
          <div className="p-4 border-t border-border bg-surface">
            <Button variant="primary" onClick={handleClose} fullWidth>
              {t('actions.done', { ns: 'common' })}
            </Button>
          </div>
        </div>
      </div>
    );
  }

  return (
    <div className="fixed inset-0 z-50 flex flex-col justify-end sm:justify-center bg-black/80 backdrop-blur-sm p-0 sm:p-4">
      <div
        className="flex flex-col w-full sm:max-w-lg mx-auto bg-surface rounded-t-xl sm:rounded-xl border border-border overflow-hidden max-h-[95vh]"
        onClick={(e) => e.stopPropagation()}
      >
        {/* Header */}
        <div className="flex items-center p-4 border-b border-border">
          <button
            onClick={() => navigate(-1)}
            className="flex items-center justify-center size-10 text-text-secondary hover:text-text-primary shrink-0 rounded-full hover:bg-white/10"
          >
            <X className="w-6 h-6" />
          </button>
          <h2 className="text-text-primary text-lg font-bold leading-tight text-center flex-1 -ml-8 pointer-events-none">{t('apiKeys.create.title')}</h2>
        </div>

        {/* Content */}
        <div className="flex-1 overflow-y-auto p-6 space-y-6">
          {/* Key Name */}
          <label className="flex flex-col">
            <p className="text-text-secondary text-sm font-medium leading-normal pb-2">{t('apiKeys.create.keyName')}</p>
            <input
              className="flex w-full rounded-lg text-text-primary focus:outline-0 focus:ring-2 focus:ring-primary border border-border bg-background h-12 placeholder:text-text-muted px-4 text-base"
              placeholder={t('apiKeys.create.keyNamePlaceholder')}
              autoFocus
              value={keyName}
              onChange={(e) => setKeyName(e.target.value)}
            />
          </label>

          {/* Resource */}
          <div>
            <p className="text-text-secondary text-sm font-medium leading-normal pb-3">{t('apiKeys.create.resource')}</p>
            <div className="flex gap-2">
              <button
                type="button"
                onClick={() => handleResourceChange('trigger')}
                className={`flex-1 py-2 px-4 rounded-lg text-sm font-medium transition-colors ${
                  resource === 'trigger'
                    ? 'bg-primary text-text-primary'
                    : 'bg-surface-hover text-text-secondary hover:bg-surface'
                }`}
              >
                {t('apiKeys.create.resourceTrigger')}
              </button>
              <button
                type="button"
                onClick={() => handleResourceChange('group')}
                className={`flex-1 py-2 px-4 rounded-lg text-sm font-medium transition-colors ${
                  resource === 'group'
                    ? 'bg-primary text-text-primary'
                    : 'bg-surface-hover text-text-secondary hover:bg-surface'
                }`}
              >
                {t('apiKeys.create.resourceGroup')}
              </button>
            </div>
          </div>

          {/* Scope Mode (trigger resource only) */}
          {resource === 'trigger' && (
            <div>
              <p className="text-text-secondary text-sm font-medium leading-normal pb-3">{t('apiKeys.create.scope')}</p>
              <div className="flex gap-2">
                <button
                  type="button"
                  onClick={() => setScopeMode('global')}
                  className={`flex-1 py-2 px-4 rounded-lg text-sm font-medium transition-colors ${
                    scopeMode === 'global'
                      ? 'bg-primary text-text-primary'
                      : 'bg-surface-hover text-text-secondary hover:bg-surface'
                  }`}
                >
                  {t('apiKeys.create.global')}
                </button>
                <button
                  type="button"
                  onClick={() => setScopeMode('per-trigger')}
                  className={`flex-1 py-2 px-4 rounded-lg text-sm font-medium transition-colors ${
                    scopeMode === 'per-trigger'
                      ? 'bg-primary text-text-primary'
                      : 'bg-surface-hover text-text-secondary hover:bg-surface'
                  }`}
                >
                  {t('apiKeys.create.perTrigger')}
                </button>
              </div>
              <p className="text-text-muted text-xs mt-2">
                {scopeMode === 'global'
                  ? t('apiKeys.create.globalDesc')
                  : t('apiKeys.create.perTriggerDesc')}
              </p>
            </div>
          )}

          {/* Trigger Selection (only for per-trigger mode) */}
          {resource === 'trigger' && scopeMode === 'per-trigger' && (
            <div>
              <p className="text-text-secondary text-sm font-medium leading-normal pb-3">{t('apiKeys.create.selectTriggers')}</p>
              {isLoadingTriggers ? (
                <p className="text-text-muted text-sm">{t('apiKeys.create.loadingTriggers')}</p>
              ) : triggers && triggers.length > 0 ? (
                <div className="flex flex-col gap-2 max-h-40 overflow-y-auto">
                  {triggers.map((trigger) => (
                    <div key={trigger.id} className="flex items-center gap-3">
                      <input
                        type="checkbox"
                        id={`trigger-${trigger.id}`}
                        checked={selectedTriggerIds.includes(trigger.id)}
                        onChange={() => handleTriggerToggle(trigger.id)}
                        className="rounded border-border bg-surface-hover text-primary focus:ring-primary h-4 w-4"
                      />
                      <label
                        htmlFor={`trigger-${trigger.id}`}
                        className="flex items-center gap-2 text-text-secondary text-sm cursor-pointer"
                      >
                        <span
                          className="w-3 h-3 rounded-full"
                          style={{ backgroundColor: trigger.color ?? undefined }}
                        />
                        {trigger.name}
                      </label>
                    </div>
                  ))}
                </div>
              ) : (
                <p className="text-text-muted text-sm">{t('apiKeys.create.noTriggers')}</p>
              )}
              {selectedTriggerIds.length === 0 && scopeMode === 'per-trigger' && (
                <p className="text-warning text-xs mt-2">{t('apiKeys.create.selectOneTrigger')}</p>
              )}
            </div>
          )}

          {/* Permissions */}
          <div>
            <p className="text-text-secondary text-sm font-medium leading-normal pb-3">{t('apiKeys.create.permissions')}</p>
            <div className="flex flex-col gap-3">
              {activePermissions.map(({ key, labelKey, descriptionKey, isDangerous }) => (
                <div key={key} className="flex items-start gap-3">
                  <input
                    type="checkbox"
                    id={`perm-${key}`}
                    checked={selectedPermissions.includes(key)}
                    onChange={() => handlePermissionToggle(key)}
                    className="rounded border-border bg-surface-hover text-primary focus:ring-primary h-5 w-5 mt-0.5"
                  />
                  <label htmlFor={`perm-${key}`} className="cursor-pointer">
                    <p className={`text-sm font-medium ${isDangerous ? 'text-warning' : 'text-text-primary'}`}>
                      {t(labelKey)}
                      {isDangerous && <span className="ml-1 text-xs">{t('apiKeys.create.elevated')}</span>}
                    </p>
                    <p className="text-text-muted text-xs">{t(descriptionKey)}</p>
                  </label>
                </div>
              ))}
            </div>
            {selectedPermissions.length === 0 && (
              <p className="text-warning text-xs mt-2">{t('apiKeys.create.selectOnePermission')}</p>
            )}
            {selectedPermissions.some(p => activePermissions.find(opt => opt.key === p)?.isDangerous) && (
              <div className="bg-warning/10 border border-warning/20 rounded-lg p-3 mt-3">
                <p className="text-warning text-xs">
                  {resource === 'group'
                    ? t('apiKeys.create.elevatedWarningGroup')
                    : t('apiKeys.create.elevatedWarning')}
                </p>
              </div>
            )}
          </div>

          {/* Preview */}
          {generatedScopes.length > 0 && (
            <div>
              <p className="text-text-muted text-xs font-medium leading-normal pb-2">{t('apiKeys.create.generatedScopes')}</p>
              <div className="flex flex-wrap gap-1">
                {generatedScopes.slice(0, 6).map((scope) => (
                  <span
                    key={scope}
                    className="px-2 py-1 bg-surface-hover text-text-secondary text-xs rounded font-mono"
                  >
                    {scope}
                  </span>
                ))}
                {generatedScopes.length > 6 && (
                  <span className="px-2 py-1 text-text-muted text-xs">
                    {t('apiKeys.create.more', { count: generatedScopes.length - 6 })}
                  </span>
                )}
              </div>
            </div>
          )}
        </div>

        {/* Footer */}
        <div className="grid grid-cols-2 gap-4 p-4 border-t border-border bg-surface">
          <Button variant="ghost" onClick={() => navigate(-1)}>{t('actions.cancel', { ns: 'common' })}</Button>
          <Button
            variant="primary"
            onClick={handleCreate}
            disabled={!canSubmit}
            isLoading={isPending}
          >
            {t('apiKeys.create.createButton')}
          </Button>
        </div>
      </div>
    </div>
  );
};
