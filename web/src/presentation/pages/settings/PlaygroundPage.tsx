import { Zap } from 'lucide-react';
import React, { useMemo, useState } from 'react';
import { useTranslation } from 'react-i18next';
import { Button } from '@/presentation/components/ui/Button';
import { useTriggerEvent, useTriggers } from '@/presentation/hooks/useTriggers';

type PlaygroundLanguage = 'curl' | 'javascript' | 'python';

const getApiBaseUrl = (): string => {
  const envUrl = import.meta.env.VITE_API_BASE_URL as string | undefined;
  if (envUrl?.startsWith('http')) {
    return envUrl.replace(/\/api\/v1\/?$/, '') + '/api/v1';
  }
  return `${window.location.origin}/api/v1`;
};

export const PlaygroundPage: React.FC = () => {
  const { t } = useTranslation('settings');
  const { data: triggers = [], isLoading: isLoadingTriggers } = useTriggers();
  const { mutate: fireEvent, isPending, isSuccess, reset } = useTriggerEvent();

  const [selectedTriggerId, setSelectedTriggerId] = useState('');
  const [language, setLanguage] = useState<PlaygroundLanguage>('curl');

  const selectedTrigger = triggers.find((trigger) => trigger.id === selectedTriggerId) ?? triggers[0];
  const triggerId = selectedTrigger?.id ?? '';
  const triggerName = selectedTrigger?.name ?? '';

  const eventUrl = `${getApiBaseUrl()}/triggers/${triggerId}/events`;

  const snippets: Record<PlaygroundLanguage, string> = useMemo(
    () => ({
      curl: `curl -X POST "${eventUrl}" \\
  -H "X-API-Key: $BC_KEY" \\
  -H "Content-Type: application/json" \\
  -d '{"metadata": {"source": "playground"}}'`,
      javascript: `await fetch("${eventUrl}", {
  method: "POST",
  headers: { "X-API-Key": process.env.BC_KEY, "Content-Type": "application/json" },
  body: JSON.stringify({ metadata: { source: "playground" } }),
});`,
      python: `import os, requests

requests.post(
    "${eventUrl}",
    headers={"X-API-Key": os.environ["BC_KEY"]},
    json={"metadata": {"source": "playground"}},
)`,
    }),
    [eventUrl],
  );

  const handleSend = () => {
    if (!triggerId) return;
    reset();
    fireEvent({ triggerId, metadata: { source: 'playground' } });
  };

  const languages: PlaygroundLanguage[] = ['curl', 'javascript', 'python'];

  return (
    <div className="flex flex-col gap-4">
      <div>
        <h1 className="text-2xl font-bold tracking-tight text-text-primary">{t('playground.title')}</h1>
        <p className="mt-0.5 text-text-secondary">{t('playground.description')}</p>
      </div>

      <div className="flex flex-col gap-2.5 rounded-lg border border-border bg-surface p-4">
        <div className="flex flex-wrap items-center gap-2.5">
          <span className="text-text-secondary">{t('playground.trigger')}</span>
          <select
            value={triggerId}
            onChange={(e) => setSelectedTriggerId(e.target.value)}
            disabled={isLoadingTriggers}
            className="rounded-md border border-border bg-background px-2.5 py-1.5 font-mono text-xs text-text-primary outline-none focus:border-primary"
          >
            {isLoadingTriggers && <option>{t('playground.loadingTriggers')}</option>}
            {!isLoadingTriggers && triggers.length === 0 && <option>{t('playground.noTriggers')}</option>}
            {triggers.map((trigger) => (
              <option key={trigger.id} value={trigger.id}>
                {trigger.name}
              </option>
            ))}
          </select>
          <div className="flex-1" />
          <Button
            variant="primary"
            onClick={handleSend}
            disabled={!triggerId}
            isLoading={isPending}
            icon={<Zap className="size-4" />}
          >
            {isPending ? t('playground.sending') : t('playground.sendTest')}
          </Button>
        </div>

        <div className="overflow-hidden rounded-md border border-border bg-background">
          <div className="flex gap-0.5 border-b border-border px-2 py-1.5">
            {languages.map((lang) => (
              <button
                key={lang}
                type="button"
                onClick={() => setLanguage(lang)}
                className={`rounded-md px-2.5 py-1 font-mono text-xs font-medium transition-colors ${
                  language === lang ? 'bg-primary/15 text-primary' : 'text-text-secondary hover:text-text-primary'
                }`}
              >
                {t(`playground.tabs.${lang}`)}
              </button>
            ))}
          </div>
          <pre className="overflow-x-auto px-3.5 py-3 font-mono text-xs leading-relaxed text-text-secondary">
            {snippets[language]}
          </pre>
        </div>

        {isSuccess && (
          <div className="flex flex-col gap-1.5">
            <p className="text-xs font-medium text-success">{t('playground.statusOk')}</p>
            <pre className="overflow-x-auto rounded-md border border-border bg-background px-3.5 py-3 font-mono text-xs leading-relaxed text-text-secondary">
              {JSON.stringify({ status: 'ok', trigger: triggerName }, null, 2)}
            </pre>
          </div>
        )}
      </div>
    </div>
  );
};
