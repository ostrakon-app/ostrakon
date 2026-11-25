import { Check, Copy, Sparkles } from 'lucide-react';
import React, { useMemo, useState } from 'react';
import { useTranslation } from 'react-i18next';
import { TriggerWithStats } from '@/domain/entities/Trigger';
import { Button } from '@/presentation/components/ui/Button';
import { Select } from '@/presentation/components/ui/Select';
import { useTenants } from '@/presentation/hooks/useTenants';

type IntegrationLanguage = 'curl' | 'javascript' | 'python';
type IntegrationCase = 'script' | 'ci' | 'web' | 'agent' | 'iot';

const LANGUAGES: IntegrationLanguage[] = ['curl', 'javascript', 'python'];

const CASES: { id: IntegrationCase; keys: string[] }[] = [
  { id: 'script', keys: ['host', 'job', 'status', 'duration_ms'] },
  { id: 'ci', keys: ['repo', 'branch', 'env', 'status', 'duration_ms'] },
  { id: 'web', keys: ['action', 'route', 'plan', 'status'] },
  { id: 'agent', keys: ['tool', 'cwd', 'session', 'host'] },
  { id: 'iot', keys: ['device', 'location', 'state', 'battery'] },
];

const getApiBaseUrl = (): string => {
  const envUrl = import.meta.env.VITE_API_BASE_URL as string | undefined;
  if (envUrl?.startsWith('http')) {
    return envUrl.replace(/\/api\/v1\/?$/, '') + '/api/v1';
  }
  return `${window.location.origin}/api/v1`;
};

const chipClassName = (active: boolean): string =>
  `rounded-full border px-2.5 py-1 text-xs transition-colors outline-none focus-visible:ring-2 focus-visible:ring-primary ${
    active
      ? 'border-primary bg-primary/10 text-primary-text'
      : 'border-border text-text-secondary hover:border-border-strong hover:text-text-primary'
  }`;

interface TriggerIntegrateTabProps {
  trigger: TriggerWithStats;
}

export const TriggerIntegrateTab: React.FC<TriggerIntegrateTabProps> = ({ trigger }) => {
  const { t } = useTranslation('triggers');
  const [language, setLanguage] = useState<IntegrationLanguage>('curl');
  const [caseId, setCaseId] = useState<IntegrationCase>('script');
  const [selectedKeys, setSelectedKeys] = useState<string[]>(CASES[0].keys);
  const [snippetCopied, setSnippetCopied] = useState(false);
  const [promptCopied, setPromptCopied] = useState(false);

  const eventUrl = `${getApiBaseUrl()}/triggers/${trigger.id}/events`;
  const batchUrl = `${eventUrl}/batch`;
  const maxBatch = trigger.maxBatchSize ?? 100;
  const { data: tenants = [] } = useTenants();
  const isPublic = trigger.visibility === 'public';
  // An organization trigger shows its owner next to the level: "Private · <org>".
  const orgName =
    trigger.ownerType === 'tenant'
      ? (tenants.find((tenant) => tenant.id === trigger.ownerId)?.name ?? trigger.ownerId)
      : undefined;
  const visibilityLabel = isPublic
    ? t('integrate.identifiers.public')
    : orgName
      ? t('integrate.identifiers.privateOrg', { name: orgName })
      : t('integrate.identifiers.private');

  const snippets: Record<IntegrationLanguage, string> = useMemo(
    () => ({
      curl: `curl -X POST "${eventUrl}" \\
  -H "X-API-Key: $OSTRAKON_API_KEY" \\
  -H "Content-Type: application/json" \\
  -d '{"metadata": {"host": "sekai", "status": "ok"}}'`,
      javascript: `await fetch("${eventUrl}", {
  method: "POST",
  headers: { "X-API-Key": process.env.OSTRAKON_API_KEY, "Content-Type": "application/json" },
  body: JSON.stringify({ metadata: { host: "sekai", status: "ok" } }),
});`,
      python: `import os, requests

requests.post(
    "${eventUrl}",
    headers={"X-API-Key": os.environ["OSTRAKON_API_KEY"]},
    json={"metadata": {"host": "sekai", "status": "ok"}},
)`,
    }),
    [eventUrl],
  );

  const activeCase = CASES.find((entry) => entry.id === caseId) ?? CASES[0];
  const metadataLines = selectedKeys
    .map((key) => `- ${key}: ${t(`integrate.ai.keys.${key}`)}`)
    .join('\n');
  const sample = `{${selectedKeys
    .slice(0, 2)
    .map((key) => `"${key}": "..."`)
    .join(', ')}}`;

  const prompt = t('integrate.ai.promptTemplate', {
    name: trigger.name,
    eventUrl,
    batchUrl,
    maxBatch,
    task: t(`integrate.ai.cases.${activeCase.id}.task`),
    metadata: metadataLines,
    suggested: t(`integrate.ai.cases.${activeCase.id}.suggested`),
    sample,
  });

  const selectCase = (id: IntegrationCase) => {
    setCaseId(id);
    setSelectedKeys(CASES.find((entry) => entry.id === id)?.keys ?? []);
  };

  const toggleKey = (key: string) => {
    setSelectedKeys((keys) =>
      keys.includes(key) ? keys.filter((entry) => entry !== key) : [...keys, key],
    );
  };

  const copy = async (value: string, markCopied: (copied: boolean) => void) => {
    await navigator.clipboard.writeText(value);
    markCopied(true);
    setTimeout(() => markCopied(false), 2000);
  };

  const identifiers = [
    { key: 'slug', value: trigger.slug ?? t('integrate.identifiers.none') },
    { key: 'triggerId', value: trigger.id },
    {
      key: 'visibility',
      value: visibilityLabel,
    },
    {
      key: 'maxBatch',
      value:
        trigger.eventMode === 'click'
          ? t('integrate.identifiers.notApplicable')
          : String(trigger.maxBatchSize ?? 100),
    },
  ];

  return (
    <div className="flex flex-col gap-4">
      <div className="grid grid-cols-[repeat(auto-fit,minmax(300px,1fr))] gap-4">
        <section className="flex min-w-0 flex-col gap-3 rounded-lg border border-border bg-surface p-4">
          <div className="flex items-center justify-between gap-3">
            <h2 className="text-sm font-semibold text-text-primary">{t('integrate.snippets.title')}</h2>
            <Button
              variant="outline"
              className="!px-2.5 !py-1 !text-xs"
              icon={snippetCopied ? <Check className="size-3.5" /> : <Copy className="size-3.5" />}
              onClick={() => void copy(snippets[language], setSnippetCopied)}
            >
              {snippetCopied ? t('integrate.copied') : t('integrate.copy')}
            </Button>
          </div>

          <div className="overflow-hidden rounded-md border border-border bg-background">
            <div className="flex gap-0.5 border-b border-border px-2 py-1.5">
              {LANGUAGES.map((value) => (
                <button
                  key={value}
                  type="button"
                  onClick={() => setLanguage(value)}
                  className={`rounded-md px-2.5 py-1 font-mono text-xs font-medium outline-none transition-colors focus-visible:ring-2 focus-visible:ring-primary ${
                    language === value
                      ? 'bg-primary text-primary-fg'
                      : 'text-text-secondary hover:text-text-primary'
                  }`}
                >
                  {t(`integrate.languages.${value}`)}
                </button>
              ))}
            </div>
            <pre className="overflow-x-auto p-3 font-mono text-xs leading-relaxed text-text-secondary">
              {snippets[language]}
            </pre>
          </div>

          <p className="text-xs text-text-secondary">{t('integrate.snippets.note')}</p>
        </section>

        <section className="flex flex-col gap-2 rounded-lg border border-border bg-surface p-4">
          <h2 className="text-sm font-semibold text-text-primary">{t('integrate.identifiers.title')}</h2>
          <dl className="flex flex-col">
            {identifiers.map(({ key, value }) => (
              <div
                key={key}
                className="flex items-start justify-between gap-3 border-t border-border py-2 first:border-t-0"
              >
                <dt className="text-sm text-text-secondary">{t(`integrate.identifiers.${key}`)}</dt>
                <dd className="break-all text-right font-mono text-xs text-text-primary">{value}</dd>
              </div>
            ))}
          </dl>
        </section>
      </div>

      <section className="flex flex-col gap-3 rounded-lg border border-border bg-surface p-4">
        <div className="flex flex-wrap items-start justify-between gap-3">
          <div className="min-w-[240px] flex-1">
            <h2 className="flex items-center gap-2 text-sm font-semibold text-text-primary">
              <Sparkles className="size-4 text-primary-text" />
              {t('integrate.ai.title')}
            </h2>
            <p className="mt-1 text-xs text-text-secondary">{t('integrate.ai.description')}</p>
          </div>
          <Button
            variant="primary"
            className="!px-3 !py-1.5 !text-xs"
            icon={promptCopied ? <Check className="size-3.5" /> : <Copy className="size-3.5" />}
            onClick={() => void copy(prompt, setPromptCopied)}
          >
            {promptCopied ? t('integrate.copied') : t('integrate.ai.copy')}
          </Button>
        </div>

        <div className="flex flex-col gap-2">
          <div className="hidden flex-wrap items-center gap-1.5 sm:flex">
            <span className="w-[150px] shrink-0 text-xs text-text-secondary">
              {t('integrate.ai.caseLabel')}
            </span>
            {CASES.map((entry) => (
              <button
                key={entry.id}
                type="button"
                onClick={() => selectCase(entry.id)}
                aria-pressed={caseId === entry.id}
                className={chipClassName(caseId === entry.id)}
              >
                {t(`integrate.ai.cases.${entry.id}.label`)}
              </button>
            ))}
          </div>

          <label className="flex flex-col gap-1 sm:hidden">
            <span className="text-xs uppercase tracking-widest text-text-secondary">
              {t('integrate.ai.caseLabel')}
            </span>
            <Select
              aria-label={t('integrate.ai.caseLabel')}
              value={caseId}
              onChange={(value) => selectCase(value as IntegrationCase)}
              options={CASES.map((entry) => ({
                value: entry.id,
                label: t(`integrate.ai.cases.${entry.id}.label`),
              }))}
            />
          </label>

          <div className="flex flex-wrap items-center gap-1.5">
            <span className="w-full shrink-0 text-xs text-text-secondary sm:w-[150px]">
              {t('integrate.ai.keysLabel')}
            </span>
            {activeCase.keys.map((key) => (
              <button
                key={key}
                type="button"
                onClick={() => toggleKey(key)}
                aria-pressed={selectedKeys.includes(key)}
                title={t(`integrate.ai.keys.${key}`)}
                className={chipClassName(selectedKeys.includes(key))}
              >
                {key}
              </button>
            ))}
          </div>
        </div>

        <pre className="max-h-[380px] overflow-y-auto whitespace-pre-wrap break-words rounded-md border border-border bg-background p-3 font-mono text-xs leading-relaxed text-text-secondary">
          {prompt}
        </pre>
      </section>
    </div>
  );
};
