import { AlertTriangle, Building2, Check, Copy, Folder, KeyRound, Zap } from 'lucide-react';
import React, { useMemo, useState } from 'react';
import { useTranslation } from 'react-i18next';
import { toast } from 'sonner';
import { APIKeyCreatedResponse } from '@/domain/entities/ApiKey';
import { Button } from '@/presentation/components/ui/Button';
import { Modal } from '@/presentation/components/ui/Modal';
import { useCreateApiKey } from '@/presentation/hooks/useApiKeys';
import { useTenants } from '@/presentation/hooks/useTenants';
import { useTriggers } from '@/presentation/hooks/useTriggers';
import { useAuthStore } from '@/presentation/stores/authStore';
import {
  API_KEY_RESOURCES,
  API_KEY_SCOPE_SECTIONS,
  DEFAULT_KEY_SCOPE_ACTIONS,
  buildApiKeyScopes,
  apiKeyScopeDraftErrors,
  scopeTarget,
  type ApiKeyAction,
  type ApiKeyResource,
  type ApiKeyScopeDraft,
  type ApiKeyScopeResource,
} from '@/shared/constants/permissions';

interface CreateKeyModalProps {
  open: boolean;
  onOpenChange: (open: boolean) => void;
}

const RESOURCE_ICONS: Record<ApiKeyResource, React.ReactNode> = {
  trigger: <Zap className="size-3.5" />,
  group: <Folder className="size-3.5" />,
  key: <KeyRound className="size-3.5" />,
  tenant: <Building2 className="size-3.5" />,
};

const PRESET_IDS: Record<ApiKeyResource, string[]> = {
  trigger: ['readOnly', 'fireEvents', 'fullAccess', 'clear'],
  group: ['readOnly', 'fullAccess', 'clear'],
  key: ['fullAccess', 'clear'],
  tenant: ['readOnly', 'fullAccess', 'clear'],
};

export const CreateKeyModal: React.FC<CreateKeyModalProps> = ({ open, onOpenChange }) => {
  const { t } = useTranslation(['settings', 'common']);
  const { mutate: createApiKey, isPending } = useCreateApiKey();
  const { data: triggers = [], isLoading: isLoadingTriggers } = useTriggers();
  const { data: tenants = [] } = useTenants();
  const currentAccountId = useAuthStore((state) => state.account?.id);

  const [keyName, setKeyName] = useState('');
  const [resource, setResource] = useState<ApiKeyResource>('trigger');
  const [actions, setActions] = useState<Partial<Record<ApiKeyScopeResource, ApiKeyAction[]>>>(
    DEFAULT_KEY_SCOPE_ACTIONS,
  );
  const [triggerTarget, setTriggerTarget] = useState<'all' | 'specific'>('all');
  const [triggerId, setTriggerId] = useState<string | undefined>(undefined);
  const [tenantTarget, setTenantTarget] = useState<'all' | 'specific'>('all');
  const [tenantId, setTenantId] = useState<string | undefined>(undefined);

  const [createdKey, setCreatedKey] = useState<APIKeyCreatedResponse | null>(null);
  const [copied, setCopied] = useState(false);

  // The create endpoint only accepts triggers owned by the account (or managed
  // through a tenant). Shared triggers are returned by GET /triggers but are
  // rejected with 403, so keep them out of the picker.
  const selectableTriggers = useMemo(
    () => triggers.filter((trigger) => !currentAccountId || trigger.accountId === currentAccountId),
    [triggers, currentAccountId],
  );

  const draft: ApiKeyScopeDraft = useMemo(
    () => ({ resource, actions, triggerTarget, triggerId, tenantTarget, tenantId }),
    [resource, actions, triggerTarget, triggerId, tenantTarget, tenantId],
  );

  const generatedScopes = useMemo(() => buildApiKeyScopes(draft), [draft]);
  const errors = useMemo(() => apiKeyScopeDraftErrors(draft), [draft]);
  const canSubmit = keyName.trim().length > 0 && errors.length === 0;

  const sections = API_KEY_SCOPE_SECTIONS[resource];

  const allActions = (scopeResource: ApiKeyScopeResource): ApiKeyAction[] => {
    if (scopeResource === 'tenant:member') {
      return API_KEY_SCOPE_SECTIONS.tenant.find((s) => s.resource === 'tenant:member')?.options.map((o) => o.action) ?? [];
    }
    return API_KEY_SCOPE_SECTIONS[scopeResource].flatMap((s) => s.options.map((o) => o.action));
  };

  const resetForm = () => {
    setKeyName('');
    setResource('trigger');
    setActions(DEFAULT_KEY_SCOPE_ACTIONS);
    setTriggerTarget('all');
    setTriggerId(undefined);
    setTenantTarget('all');
    setTenantId(undefined);
  };

  const handleResourceChange = (next: ApiKeyResource) => {
    setResource(next);
    setActions(next === 'trigger' ? DEFAULT_KEY_SCOPE_ACTIONS : {});
    if (next === 'tenant' && !tenantId && tenants.length > 0) {
      setTenantTarget('specific');
      setTenantId(tenants[0].id);
    }
  };

  const toggleAction = (scopeResource: ApiKeyScopeResource, action: ApiKeyAction) => {
    setActions((prev) => {
      const current = prev[scopeResource] ?? [];
      const next = current.includes(action) ? current.filter((a) => a !== action) : [...current, action];
      return { ...prev, [scopeResource]: next };
    });
  };

  const applyPreset = (preset: string) => {
    const next: Partial<Record<ApiKeyScopeResource, ApiKeyAction[]>> = {};
    if (preset === 'readOnly') {
      next[resource] = ['read'];
    } else if (preset === 'fireEvents') {
      next.trigger = ['hit'];
    } else if (preset === 'fullAccess') {
      sections.forEach((section) => {
        next[section.resource] = allActions(section.resource);
      });
    }
    setActions(next);
  };

  const handleCreate = () => {
    if (!canSubmit) return;
    createApiKey(
      { name: keyName.trim(), scopes: generatedScopes },
      {
        onSuccess: (data) => {
          setCopied(false);
          setCreatedKey(data);
        },
        onError: () => {
          toast.error(t('settings:apiKeys.create.error'));
        },
      },
    );
  };

  const handleDone = () => {
    setCreatedKey(null);
    resetForm();
    onOpenChange(false);
  };

  const handleCopy = async () => {
    if (!createdKey) return;
    await navigator.clipboard.writeText(createdKey.key);
    setCopied(true);
  };

  const tenantSelectValue = tenantTarget === 'specific' && tenantId ? tenantId : '*';

  return (
    <>
      <Modal
        open={open && !createdKey}
        onOpenChange={onOpenChange}
        title={t('settings:apiKeys.create.title')}
        className="max-w-2xl! max-h-[85vh] overflow-y-auto"
        footer={
          <>
            <Button variant="ghost" onClick={() => onOpenChange(false)}>
              {t('common:actions.cancel')}
            </Button>
            <Button variant="primary" onClick={handleCreate} disabled={!canSubmit} isLoading={isPending}>
              {t('settings:apiKeys.create.createButton')}
            </Button>
          </>
        }
      >
        <div className="flex flex-col gap-3.5">
          <label className="flex flex-col gap-1.5">
            <span className="text-sm font-medium text-text-primary">{t('settings:apiKeys.create.name')}</span>
            <input
              value={keyName}
              onChange={(e) => setKeyName(e.target.value)}
              placeholder={t('settings:apiKeys.create.namePlaceholder')}
              autoFocus
              className="rounded-md border border-border bg-background px-3 py-2 text-sm text-text-primary outline-none placeholder:text-text-muted focus:border-primary focus-visible:ring-2 focus-visible:ring-primary"
            />
          </label>

          <div className="flex flex-col gap-2.5">
            <div className="flex flex-wrap items-center gap-2">
              <span className="flex-1 text-sm font-medium text-text-primary">
                {t('settings:apiKeys.create.permissions')}
              </span>
              {PRESET_IDS[resource].map((preset) => (
                <button
                  key={preset}
                  type="button"
                  onClick={() => applyPreset(preset)}
                  className="rounded-full border border-border px-3 py-0.5 text-xs text-text-secondary transition-colors hover:border-primary hover:text-text-primary"
                >
                  {t(`settings:apiKeys.presets.${preset}`)}
                </button>
              ))}
            </div>

            <div className="flex flex-wrap gap-1 rounded-md border border-border bg-background p-1">
              {API_KEY_RESOURCES.map((r) => {
                const selected = r.id === resource;
                const count =
                  r.id === 'tenant'
                    ? (actions.tenant?.length ?? 0) + (actions['tenant:member']?.length ?? 0)
                    : (actions[r.id]?.length ?? 0);
                return (
                  <button
                    key={r.id}
                    type="button"
                    onClick={() => handleResourceChange(r.id)}
                    aria-pressed={selected}
                    className={`flex min-w-24 flex-1 items-center justify-center gap-1.5 rounded px-2 py-1.5 text-sm font-medium transition-colors ${
                      selected ? 'bg-primary text-text-primary' : 'text-text-secondary hover:bg-surface-hover hover:text-text-primary'
                    }`}
                  >
                    {RESOURCE_ICONS[r.id]}
                    <span>{t(`settings:apiKeys.resources.${r.id}`)}</span>
                    {count > 0 && (
                      <span
                        className={`min-w-4 rounded-full px-1 text-center font-mono text-xs leading-4 ${
                          selected ? 'bg-background/20 text-text-primary' : 'bg-surface-hover text-text-muted'
                        }`}
                      >
                        {count}
                      </span>
                    )}
                  </button>
                );
              })}
            </div>

            {resource === 'trigger' && (
              <div className="flex flex-wrap items-center gap-2.5">
                <div className="flex gap-0.5 rounded-md border border-border bg-background p-0.5">
                  {(['all', 'specific'] as const).map((mode) => (
                    <button
                      key={mode}
                      type="button"
                      onClick={() => setTriggerTarget(mode)}
                      className={`rounded-sm px-3 py-1 text-sm font-medium transition-colors ${
                        triggerTarget === mode ? 'bg-primary text-text-primary' : 'text-text-secondary hover:text-text-primary'
                      }`}
                    >
                      {t(`settings:apiKeys.target.${mode === 'all' ? 'allTriggers' : 'specificTrigger'}`)}
                    </button>
                  ))}
                </div>
                {triggerTarget === 'specific' && (
                  <select
                    value={triggerId ?? ''}
                    onChange={(e) => setTriggerId(e.target.value || undefined)}
                    disabled={isLoadingTriggers}
                    className="rounded-md border border-border bg-background px-2.5 py-1.5 font-mono text-xs text-text-primary outline-none focus:border-primary"
                  >
                    <option value="" disabled>
                      {t('settings:apiKeys.target.selectTrigger')}
                    </option>
                    {selectableTriggers.map((trigger) => (
                      <option key={trigger.id} value={trigger.id}>
                        {trigger.name}
                      </option>
                    ))}
                  </select>
                )}
              </div>
            )}

            {resource === 'tenant' && (
              <div className="flex flex-wrap items-center gap-2.5">
                <span className="text-sm text-text-secondary">{t('settings:apiKeys.target.tenant')}</span>
                <select
                  value={tenantSelectValue}
                  onChange={(e) => {
                    if (e.target.value === '*') {
                      setTenantTarget('all');
                      setTenantId(undefined);
                    } else {
                      setTenantTarget('specific');
                      setTenantId(e.target.value);
                    }
                  }}
                  className="rounded-md border border-border bg-background px-2.5 py-1.5 font-mono text-xs text-text-primary outline-none focus:border-primary"
                >
                  <option value="*">{t('settings:apiKeys.target.allTenants')}</option>
                  {tenants.map((tenant) => (
                    <option key={tenant.id} value={tenant.id}>
                      {tenant.name}
                    </option>
                  ))}
                </select>
                <span className="text-xs text-text-muted">{t('settings:apiKeys.target.tenantHint')}</span>
              </div>
            )}

            {sections.map((section) => (
              <div key={section.resource} className="flex flex-col gap-2">
                {section.titleKey && (
                  <div className="pt-1 text-xs font-medium uppercase tracking-widest text-text-muted">
                    {t(`settings:${section.titleKey}`)}
                  </div>
                )}
                <div className="grid gap-1.5 [grid-template-columns:repeat(auto-fit,minmax(230px,1fr))]">
                  {section.options.map((option) => {
                    const selected = (actions[section.resource] ?? []).includes(option.action);
                    return (
                      <button
                        key={option.action}
                        type="button"
                        role="checkbox"
                        aria-checked={selected}
                        onClick={() => toggleAction(section.resource, option.action)}
                        className={`flex items-start gap-2.5 rounded-md border p-2.5 text-left transition-colors ${
                          selected ? 'border-primary' : 'border-border hover:border-border-hover'
                        }`}
                      >
                        <span
                          className={`mt-0.5 flex size-4 flex-none items-center justify-center rounded border ${
                            selected ? 'border-primary bg-primary text-text-primary' : 'border-border'
                          }`}
                        >
                          {selected && <Check className="size-3" />}
                        </span>
                        <span className="min-w-0">
                          <span className="flex flex-wrap items-baseline gap-x-1.5 text-sm font-medium">
                            <span className={option.isDangerous ? 'text-warning' : 'text-text-primary'}>
                              {t(`settings:${option.labelKey}`)}
                            </span>
                            <span className="font-mono text-xs text-text-muted">
                              {`${section.resource}:${option.action}:${scopeTarget(section.resource, draft)}`}
                            </span>
                          </span>
                          <span className="mt-0.5 block text-xs text-text-secondary">
                            {t(`settings:${option.descriptionKey}`)}
                          </span>
                        </span>
                      </button>
                    );
                  })}
                </div>
              </div>
            ))}
          </div>

          {errors.length > 0 && (
            <p className="text-xs text-warning">{t(`settings:apiKeys.validation.${errors[0]}`)}</p>
          )}

          {generatedScopes.length > 0 && (
            <div className="flex min-h-6 flex-wrap items-center gap-1.5">
              <span className="text-xs text-text-muted">{t('settings:apiKeys.create.generatedScopes')}</span>
              {generatedScopes.map((scope) => (
                <span
                  key={scope}
                  className="rounded border border-border bg-background px-1.5 py-0.5 font-mono text-xs text-text-secondary"
                >
                  {scope}
                </span>
              ))}
            </div>
          )}
        </div>
      </Modal>

      <Modal
        open={!!createdKey}
        onOpenChange={() => undefined}
        hideCloseButton
        title={t('settings:apiKeys.reveal.title')}
        icon={<KeyRound className="size-4 text-primary" />}
        className="max-w-xl!"
        footer={
          <Button variant="primary" onClick={handleDone}>
            {t('common:actions.done')}
          </Button>
        }
      >
        {createdKey && (
          <div className="flex flex-col gap-3">
            <div className="flex flex-wrap items-center gap-1.5">
              <span className="font-semibold text-text-primary">{createdKey.name}</span>
              {createdKey.scopes.map((scope) => (
                <span
                  key={scope}
                  className="rounded border border-border bg-background px-1.5 py-0.5 font-mono text-xs text-text-secondary"
                >
                  {scope}
                </span>
              ))}
            </div>

            <div className="flex items-center gap-2 rounded-md border border-border-strong bg-background px-3 py-2.5">
              <span className="min-w-0 flex-1 select-all font-mono text-sm text-text-primary break-all">
                {createdKey.key}
              </span>
              <Button variant="outline" onClick={handleCopy} icon={copied ? <Check className="size-4" /> : <Copy className="size-4" />}>
                {copied ? t('settings:apiKeys.reveal.copied') : t('settings:apiKeys.reveal.copy')}
              </Button>
            </div>

            <div className="flex items-start gap-2.5 rounded-md border border-warning p-3">
              <AlertTriangle className="mt-0.5 size-4 flex-none text-warning" />
              <div className="flex flex-col gap-0.5">
                <span className="font-semibold text-text-primary">{t('settings:apiKeys.reveal.warning')}</span>
                <span className="text-xs text-text-secondary">{t('settings:apiKeys.reveal.warningBody')}</span>
              </div>
            </div>
          </div>
        )}
      </Modal>
    </>
  );
};
