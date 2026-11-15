import { ArrowRight } from 'lucide-react';
import React, { useState } from 'react';
import { useTranslation } from 'react-i18next';
import { useNavigate } from 'react-router-dom';
import { CodeBlock } from '@/presentation/components/features/docs';
import { Tabs } from '@/presentation/components/ui';
import { API_SECTIONS, GUIDES } from '@/shared/constants/docsNavigation';
import { getApiBaseUrl } from '@/shared/utils/apiBaseUrl';

const QUICK_START_STEPS = ['account', 'trigger', 'event'] as const;

export const DocsOverview: React.FC = () => {
  const { t } = useTranslation('docs');
  const navigate = useNavigate();
  const [language, setLanguage] = useState('curl');
  const base = getApiBaseUrl();

  const code = {
    curl: {
      language: 'bash',
      value: `curl -X POST "${base}/triggers" \\
  -H "X-API-Key: $BC_KEY" \\
  -H "Content-Type: application/json" \\
  -d '{"name": "backup-done"}'`,
    },
    javascript: {
      language: 'javascript',
      value: `await fetch("${base}/triggers", {
  method: "POST",
  headers: { "X-API-Key": process.env.BC_KEY, "Content-Type": "application/json" },
  body: JSON.stringify({ name: "backup-done" }),
});`,
    },
    python: {
      language: 'python',
      value: `import os, requests

requests.post(
    "${base}/triggers",
    headers={"X-API-Key": os.environ["BC_KEY"]},
    json={"name": "backup-done"},
)`,
    },
  } as const;

  const languageTabs = (Object.keys(code) as Array<keyof typeof code>).map((id) => ({
    id,
    label: id === 'curl' ? 'cURL' : id === 'javascript' ? 'JavaScript' : 'Python',
    content: <CodeBlock code={code[id].value} language={code[id].language} />,
  }));

  return (
    <div className="flex flex-col gap-6">
      <header>
        <h1 className="text-2xl font-bold tracking-tight text-text-primary">{t('overview.title')}</h1>
        <p className="mt-1 text-text-secondary">{t('overview.subtitle')}</p>
      </header>

      {/* Quick start */}
      <section className="flex flex-col gap-4">
        <h2 className="text-base font-semibold text-text-primary">{t('overview.quickStart.title')}</h2>
        <ol className="flex flex-col gap-4">
          {QUICK_START_STEPS.map((step, index) => (
            <li key={step} className="flex gap-3.5">
              <span className="flex size-6 flex-none items-center justify-center rounded-full border border-border font-mono text-xs text-primary">
                {index + 1}
              </span>
              <div className="flex min-w-0 flex-col gap-1">
                <p className="text-sm font-semibold text-text-primary">
                  {t(`overview.quickStart.steps.${step}.title`)}
                </p>
                <p className="text-sm text-text-secondary">
                  {t(`overview.quickStart.steps.${step}.body`)}
                </p>
              </div>
            </li>
          ))}
        </ol>
        <Tabs items={languageTabs} value={language} onValueChange={setLanguage} />
      </section>

      {/* Guides */}
      <section className="flex flex-col gap-3">
        <h2 className="text-base font-semibold text-text-primary">{t('overview.guides')}</h2>
        <div className="grid grid-cols-1 gap-2.5 sm:grid-cols-2">
          {GUIDES.map((guide) => (
            <button
              key={guide.slug}
              type="button"
              onClick={() => navigate(`/docs/guides/${guide.slug}`)}
              className="flex items-center gap-2.5 rounded-xl border border-border bg-surface px-3 py-2.5 text-left transition-colors hover:border-border-strong focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-primary"
            >
              <span className="text-primary [&>svg]:size-4">{guide.icon}</span>
              <span className="min-w-0">
                <span className="block text-sm font-medium text-text-primary">
                  {t(`sidebar.guidesList.${guide.slug}`, guide.title)}
                </span>
                <span className="block text-xs text-text-secondary">
                  {t(`overview.guideDescriptions.${guide.slug}`, '')}
                </span>
              </span>
            </button>
          ))}
        </div>
      </section>

      {/* API reference */}
      <section className="flex flex-col gap-3">
        <h2 className="text-base font-semibold text-text-primary">{t('overview.apiReference')}</h2>
        <div className="grid grid-cols-1 gap-2.5 sm:grid-cols-2 lg:grid-cols-3">
          {API_SECTIONS.map((section) => (
            <button
              key={section.tag}
              type="button"
              onClick={() => navigate(`/docs/api/${encodeURIComponent(section.tag)}`)}
              className="flex items-center gap-2.5 rounded-xl border border-border bg-surface px-3 py-2.5 text-left transition-colors hover:border-border-strong focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-primary"
            >
              <span className="text-primary [&>svg]:size-4">{section.icon}</span>
              <span className="min-w-0 flex-1 text-sm font-medium text-text-primary">
                {t(`sidebar.apiSections.${section.tag}`, section.title)}
              </span>
              <ArrowRight className="size-4 text-text-muted" />
            </button>
          ))}
        </div>
      </section>

      {/* Base URL */}
      <section className="flex flex-col gap-2 rounded-xl border border-border bg-surface p-4">
        <h2 className="text-sm font-semibold text-text-primary">{t('overview.baseUrl.title')}</h2>
        <code className="w-fit rounded-lg bg-background px-2 py-1 font-mono text-sm text-primary">
          {base}
        </code>
      </section>
    </div>
  );
};
