import { AlertTriangle, Copy, ExternalLink, RefreshCw } from 'lucide-react';
import React, { useEffect } from 'react';
import { useTranslation } from 'react-i18next';
import { Button, toastSuccess } from '@/presentation/components/ui';
import { useSystemInfo } from '@/presentation/hooks/useSystemInfo';
import { WEB_BUILD } from '@/shared/buildInfo';
import { CLI_INSTALL_COMMAND, CLI_RELEASES_URL, LICENSE_URL, REPO_URL, docsUrl } from '@/shared/constants/project';
import {
  commitsMismatch,
  formatVersionInfo,
  migrationNeedsAttention,
  releaseUrl,
  shortCommit,
} from '@/shared/utils/versionInfo';

const copyText = async (text: string): Promise<void> => {
  if (navigator.clipboard?.writeText) {
    await navigator.clipboard.writeText(text);
    return;
  }
  // Insecure context or old browser: fall back to a throwaway textarea.
  const area = document.createElement('textarea');
  area.value = text;
  area.style.position = 'fixed';
  area.style.opacity = '0';
  document.body.appendChild(area);
  area.select();
  try {
    document.execCommand('copy');
  } finally {
    document.body.removeChild(area);
  }
};

const Row: React.FC<{ label: string; children: React.ReactNode }> = ({ label, children }) => (
  <div className="flex items-baseline justify-between gap-4 border-b border-border py-2 last:border-b-0">
    <dt className="text-text-secondary">{label}</dt>
    <dd className="text-right font-mono text-text-primary">{children}</dd>
  </div>
);

const linkClass =
  'inline-flex items-center gap-1.5 text-primary-text hover:underline focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-primary rounded-sm';

export const AboutPage: React.FC = () => {
  const { t, i18n } = useTranslation('settings');
  const { data: api, isError, refetch } = useSystemInfo();

  // Opening About is the moment someone compares versions: always ask the server.
  useEffect(() => {
    void refetch();
  }, [refetch]);

  const mismatch = api !== undefined && commitsMismatch(WEB_BUILD.commit, api.commit);
  const migrationWarning = api && migrationNeedsAttention(api.migration)
    ? t(api.migration.dirty ? 'about.migrationDirty' : 'about.migrationBehind')
    : null;
  const changelogUrl = releaseUrl(WEB_BUILD.version);

  const handleCopy = async () => {
    await copyText(formatVersionInfo(WEB_BUILD, api));
    toastSuccess(t('about.copied'));
  };

  const handleCopyInstall = async () => {
    await copyText(CLI_INSTALL_COMMAND);
    toastSuccess(t('about.cliCopied'));
  };

  return (
    <div className="flex flex-col gap-4">
      <div className="flex items-start justify-between gap-3">
        <div>
          <h1 className="text-2xl font-bold tracking-tight text-text-primary">{t('about.title')}</h1>
          <p className="mt-0.5 text-text-secondary">{t('about.description')}</p>
        </div>
        <Button variant="secondary" size="sm" icon={<Copy className="size-4" />} onClick={() => void handleCopy()}>
          {t('about.copy')}
        </Button>
      </div>

      {mismatch && (
        <div
          role="alert"
          className="flex items-start gap-3 rounded-lg border border-warning/40 bg-warning/10 p-4"
        >
          <AlertTriangle className="mt-0.5 size-4 flex-none text-warning" aria-hidden="true" />
          <div className="min-w-0 flex-1">
            <p className="font-medium text-text-primary">{t('about.mismatchTitle')}</p>
            <p className="mt-0.5 text-text-secondary">
              {t('about.mismatchBody', {
                web: shortCommit(WEB_BUILD.commit),
                api: shortCommit(api.commit ?? ''),
              })}
            </p>
          </div>
          <Button size="sm" icon={<RefreshCw className="size-4" />} onClick={() => window.location.reload()}>
            {t('about.reload')}
          </Button>
        </div>
      )}

      <section className="rounded-lg border border-border bg-surface p-4">
        <h2 className="text-xs font-medium uppercase tracking-widest text-text-secondary">{t('about.webTitle')}</h2>
        <dl className="mt-2">
          <Row label={t('about.version')}>{WEB_BUILD.version}</Row>
          <Row label={t('about.commit')}>{shortCommit(WEB_BUILD.commit)}</Row>
          <Row label={t('about.buildDate')}>{WEB_BUILD.buildDate}</Row>
        </dl>
      </section>

      <section className="rounded-lg border border-border bg-surface p-4">
        <h2 className="text-xs font-medium uppercase tracking-widest text-text-secondary">{t('about.apiTitle')}</h2>
        {api ? (
          <dl className="mt-2">
            <Row label={t('about.version')}>{api.version}</Row>
            {api.commit !== undefined && <Row label={t('about.commit')}>{shortCommit(api.commit)}</Row>}
            {api.buildDate !== undefined && <Row label={t('about.buildDate')}>{api.buildDate}</Row>}
            {api.environment !== undefined && <Row label={t('about.environment')}>{api.environment}</Row>}
            {api.migration && (
              <Row label={t('about.migration')}>
                <span className={migrationWarning ? 'text-warning' : undefined}>
                  {t('about.migrationValue', {
                    applied: api.migration.applied,
                    expected: api.migration.expected,
                  })}
                </span>
              </Row>
            )}
            {api.timescaledbVersion !== undefined && api.timescaledbVersion !== '' && <Row label={t('about.timescaledb')}>{api.timescaledbVersion}</Row>}
          </dl>
        ) : (
          isError && <p className="mt-2 text-text-secondary">{t('about.apiUnavailable')}</p>
        )}
        {migrationWarning && (
          <p role="alert" className="mt-2 flex items-center gap-2 text-warning">
            <AlertTriangle className="size-4 flex-none" aria-hidden="true" />
            {migrationWarning}
          </p>
        )}
      </section>

      <section className="rounded-lg border border-border bg-surface p-4">
        <h2 className="text-xs font-medium uppercase tracking-widest text-text-secondary">{t('about.cliTitle')}</h2>
        <p className="mt-2 text-text-secondary">{t('about.cliDescription')}</p>
        <div className="mt-2 flex items-center gap-2 rounded-md border border-border bg-surface-elevated p-2">
          <code className="min-w-0 flex-1 overflow-x-auto whitespace-nowrap font-mono text-text-primary">
            {CLI_INSTALL_COMMAND}
          </code>
          <Button
            variant="secondary"
            size="sm"
            icon={<Copy className="size-4" />}
            aria-label={t('about.cliCopyLabel')}
            onClick={() => void handleCopyInstall()}
          >
            {t('about.copy')}
          </Button>
        </div>
        <ul className="mt-3 flex flex-col gap-2">
          <li>
            <a href={CLI_RELEASES_URL} target="_blank" rel="noopener noreferrer" className={linkClass}>
              {t('about.cliReleases')}
              <ExternalLink className="size-3.5" aria-hidden="true" />
            </a>
          </li>
          <li>
            <a
              href={docsUrl(i18n.language, '/guides/cli/')}
              target="_blank"
              rel="noopener noreferrer"
              className={linkClass}
            >
              {t('about.cliGuide')}
              <ExternalLink className="size-3.5" aria-hidden="true" />
            </a>
          </li>
        </ul>
      </section>

      <section className="rounded-lg border border-border bg-surface p-4">
        <h2 className="text-xs font-medium uppercase tracking-widest text-text-secondary">{t('about.linksTitle')}</h2>
        <ul className="mt-2 flex flex-col gap-2">
          {changelogUrl && (
            <li>
              <a href={changelogUrl} target="_blank" rel="noopener noreferrer" className={linkClass}>
                {t('about.changelog')}
                <ExternalLink className="size-3.5" aria-hidden="true" />
              </a>
            </li>
          )}
          <li>
            <a href={REPO_URL} target="_blank" rel="noopener noreferrer" className={linkClass}>
              {t('about.repository')}
              <ExternalLink className="size-3.5" aria-hidden="true" />
            </a>
          </li>
          <li>
            <a href={docsUrl(i18n.language)} target="_blank" rel="noopener noreferrer" className={linkClass}>
              {t('about.documentation')}
              <ExternalLink className="size-3.5" aria-hidden="true" />
            </a>
          </li>
          <li>
            <a href={LICENSE_URL} target="_blank" rel="noopener noreferrer" className={linkClass}>
              {t('about.license')}
              <ExternalLink className="size-3.5" aria-hidden="true" />
            </a>
          </li>
        </ul>
      </section>
    </div>
  );
};
