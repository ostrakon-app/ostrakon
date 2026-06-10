import { Rocket, BadgeCheck, Waves, Users2 } from 'lucide-react';
import React from 'react';
import { useTranslation } from 'react-i18next';
import { useNavigate } from 'react-router-dom';
import { GUIDES, API_SECTIONS } from '@/shared/constants/docsNavigation';

export const DocsOverview: React.FC = () => {
  const navigate = useNavigate();
  const { t } = useTranslation('docs');

  return (
    <div className="space-y-8">
      {/* Header */}
      <div>
        <h1 className="text-3xl font-bold text-text-primary mb-2">
          {t('overview.title')}
        </h1>
        <p className="text-text-secondary text-lg">
          {t('overview.subtitle')}
        </p>
      </div>

      {/* Quick Start */}
      <div className="p-6 rounded-lg bg-gradient-to-r from-primary/20 to-purple-500/20 border border-primary/30">
        <h2 className="text-xl font-semibold text-text-primary mb-2">{t('overview.quickStart.title')}</h2>
        <p className="text-text-secondary mb-4">
          {t('overview.quickStart.description')}
        </p>
        <button
          onClick={() => navigate('/docs/guides/getting-started')}
          className="inline-flex items-center gap-2 px-4 py-2 bg-primary text-text-primary rounded-lg hover:bg-primary/90 transition-colors"
        >
          <Rocket className="w-5 h-5" />
          {t('overview.quickStart.button')}
        </button>
      </div>

      {/* Guides Section */}
      <div>
        <h2 className="text-xl font-semibold text-text-primary mb-4">{t('overview.guides')}</h2>
        <div className="grid grid-cols-1 md:grid-cols-2 gap-4">
          {GUIDES.map((guide) => (
            <button
              key={guide.slug}
              onClick={() => navigate(`/docs/guides/${guide.slug}`)}
              className="flex items-start gap-4 p-4 rounded-lg bg-surface border border-border hover:border-border-hover transition-colors text-left"
            >
              <div className="p-2 rounded-lg bg-primary/20 text-primary">
                {guide.icon}
              </div>
              <div>
                <h3 className="font-medium text-text-primary">{guide.title}</h3>
                <p className="text-sm text-text-muted mt-1">
                  {t(`overview.guideDescriptions.${guide.slug}`, '')}
                </p>
              </div>
            </button>
          ))}
        </div>
      </div>

      {/* API Reference Section */}
      <div>
        <h2 className="text-xl font-semibold text-text-primary mb-4">{t('overview.apiReference')}</h2>
        <div className="grid grid-cols-2 md:grid-cols-3 lg:grid-cols-4 gap-3">
          {API_SECTIONS.map((section) => (
            <button
              key={section.tag}
              onClick={() => navigate(`/docs/api/${encodeURIComponent(section.tag)}`)}
              className="flex items-center gap-3 p-3 rounded-lg bg-surface border border-border hover:border-border-hover transition-colors text-left"
            >
              <span className="text-text-secondary">
                {section.icon}
              </span>
              <span className="text-sm font-medium text-text-secondary">{section.title}</span>
            </button>
          ))}
        </div>
      </div>

      {/* Info Cards */}
      <div className="grid grid-cols-1 md:grid-cols-3 gap-4">
        <div className="p-4 rounded-lg bg-surface border border-border">
          <div className="flex items-center gap-2 mb-2">
            <BadgeCheck className="w-4 h-4 text-success" />
            <h3 className="font-medium text-text-primary">{t('overview.infoCards.authentication.title')}</h3>
          </div>
          <p className="text-sm text-text-muted">
            {t('overview.infoCards.authentication.description')}
          </p>
        </div>

        <div className="p-4 rounded-lg bg-surface border border-border">
          <div className="flex items-center gap-2 mb-2">
            <Waves className="w-4 h-4 text-info" />
            <h3 className="font-medium text-text-primary">{t('overview.infoCards.realtime.title')}</h3>
          </div>
          <p className="text-sm text-text-muted">
            {t('overview.infoCards.realtime.description')}
          </p>
        </div>

        <div className="p-4 rounded-lg bg-surface border border-border">
          <div className="flex items-center gap-2 mb-2">
            <Users2 className="w-4 h-4 text-primary" />
            <h3 className="font-medium text-text-primary">{t('overview.infoCards.multiTenant.title')}</h3>
          </div>
          <p className="text-sm text-text-muted">
            {t('overview.infoCards.multiTenant.description')}
          </p>
        </div>
      </div>

      {/* Base URL */}
      <div className="p-4 rounded-lg bg-surface border border-border">
        <h3 className="font-medium text-text-primary mb-2">{t('overview.baseUrl.title')}</h3>
        <code className="text-sm text-primary bg-surface-hover px-2 py-1 rounded">
          {t('overview.baseUrl.url')}
        </code>
      </div>
    </div>
  );
};
