import { ArrowRight } from 'lucide-react';
import React, { useRef, useState } from 'react';
import { useTranslation } from 'react-i18next';
import { useNavigate } from 'react-router-dom';
import { CodeBlock } from '@/presentation/components/features/docs';
import { API_SECTIONS, GUIDES } from '@/shared/constants/docsNavigation';
import { getApiBaseUrl } from '@/shared/utils/apiBaseUrl';

const QUICK_START_STEPS = ['account', 'trigger', 'event'] as const;

const LANGUAGES = [
  { id: 'curl', label: 'cURL', language: 'bash' },
  { id: 'javascript', label: 'JavaScript', language: 'javascript' },
  { id: 'python', label: 'Python', language: 'python' },
] as const;

type LanguageId = (typeof LANGUAGES)[number]['id'];

export const DocsOverview: React.FC = () => {
  const { t } = useTranslation('docs');
  const navigate = useNavigate();
  const [language, setLanguage] = useState<LanguageId>('curl');
  const tabRefs = useRef<Array<HTMLButtonElement | null>>([]);
  const base = getApiBaseUrl();

  const activeLanguage = LANGUAGES.find((lang) => lang.id === language) ?? LANGUAGES[0];

  const handleTabKeyDown = (event: React.KeyboardEvent) => {
    const currentIndex = LANGUAGES.findIndex((lang) => lang.id === language);
    let nextIndex = -1;
    if (event.key === 'ArrowRight') nextIndex = (currentIndex + 1) % LANGUAGES.length;
    else if (event.key === 'ArrowLeft') nextIndex = (currentIndex - 1 + LANGUAGES.length) % LANGUAGES.length;
    else if (event.key === 'Home') nextIndex = 0;
    else if (event.key === 'End') nextIndex = LANGUAGES.length - 1;

    if (nextIndex < 0) return;
    event.preventDefault();
    setLanguage(LANGUAGES[nextIndex].id);
    tabRefs.current[nextIndex]?.focus();
  };

  const code: Record<LanguageId, string> = {
    curl: `curl -X POST "${base}/triggers" \\
  -H "X-API-Key: $BC_KEY" \\
  -H "Content-Type: application/json" \\
  -d '{"name": "backup-done"}'`,
    javascript: `await fetch("${base}/triggers", {
  method: "POST",
  headers: { "X-API-Key": process.env.BC_KEY, "Content-Type": "application/json" },
  body: JSON.stringify({ name: "backup-done" }),
});`,
    python: `import os, requests

requests.post(
    "${base}/triggers",
    headers={"X-API-Key": os.environ["BC_KEY"]},
    json={"name": "backup-done"},
)`,
  };

  return (
    <div className="flex flex-col gap-3.5">
      <header>
        <h1 className="text-2xl font-bold tracking-tight text-text-primary">{t('overview.title')}</h1>
        <p className="mt-0.5 text-text-secondary">{t('overview.subtitle')}</p>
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
        <div className="overflow-hidden rounded-lg border border-border bg-surface">
          <div
            role="tablist"
            aria-label={t('overview.codeTabs')}
            className="flex gap-0.5 border-b border-border px-2 py-1.5"
          >
            {LANGUAGES.map((lang, index) => {
              const selected = language === lang.id;
              return (
                <button
                  key={lang.id}
                  ref={(element) => {
                    tabRefs.current[index] = element;
                  }}
                  type="button"
                  role="tab"
                  id={`overview-code-tab-${lang.id}`}
                  aria-selected={selected}
                  aria-controls="overview-code-panel"
                  tabIndex={selected ? 0 : -1}
                  onClick={() => setLanguage(lang.id)}
                  onKeyDown={handleTabKeyDown}
                  className={`rounded-sm px-2.5 py-1 font-mono text-xs font-medium transition-colors focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-primary ${
                    selected
                      ? 'bg-primary/15 text-primary'
                      : 'text-text-secondary hover:text-text-primary'
                  }`}
                >
                  {lang.label}
                </button>
              );
            })}
          </div>
          <div
            role="tabpanel"
            id="overview-code-panel"
            aria-labelledby={`overview-code-tab-${language}`}
            tabIndex={0}
            className="outline-none"
          >
            <CodeBlock
              code={code[language]}
              language={activeLanguage.language}
              variant="plain"
              bordered={false}
            />
          </div>
        </div>
      </section>

      {/* Guides */}
      <section className="flex flex-col gap-3">
        <h2 className="text-base font-semibold text-text-primary">{t('overview.guides')}</h2>
        <div className="grid gap-2.5 [grid-template-columns:repeat(auto-fill,minmax(220px,1fr))]">
          {GUIDES.map((guide) => (
            <button
              key={guide.slug}
              type="button"
              onClick={() => navigate(`/docs/guides/${guide.slug}`)}
              className="flex items-center gap-2.5 rounded-lg border border-border bg-surface px-3 py-2.5 text-left transition-colors hover:border-border-strong focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-primary"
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
        <div className="grid gap-2.5 [grid-template-columns:repeat(auto-fill,minmax(220px,1fr))]">
          {API_SECTIONS.map((section) => (
            <button
              key={section.tag}
              type="button"
              onClick={() => navigate(`/docs/api/${encodeURIComponent(section.tag)}`)}
              className="flex items-center gap-2.5 rounded-lg border border-border bg-surface px-3 py-2.5 text-left transition-colors hover:border-border-strong focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-primary"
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
      <section className="flex flex-col gap-2 rounded-lg border border-border bg-surface p-4">
        <h2 className="text-sm font-semibold text-text-primary">{t('overview.baseUrl.title')}</h2>
        <code className="w-fit rounded-sm bg-background px-2 py-1 font-mono text-sm text-primary">
          {base}
        </code>
      </section>
    </div>
  );
};
