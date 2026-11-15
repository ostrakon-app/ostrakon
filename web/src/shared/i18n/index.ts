import i18n from 'i18next';
import { initReactI18next } from 'react-i18next';
import enCommandPalette from './locales/en/commandPalette.json';
import enCommon from './locales/en/common.json';
import enDashboard from './locales/en/dashboard.json';
import enDocs from './locales/en/docs.json';
import enEvents from './locales/en/events.json';
import enOrganizations from './locales/en/organizations.json';
import enSettings from './locales/en/settings.json';
import enTriggers from './locales/en/triggers.json';
import frCommandPalette from './locales/fr/commandPalette.json';
import frCommon from './locales/fr/common.json';
import frDashboard from './locales/fr/dashboard.json';
import frDocs from './locales/fr/docs.json';
import frEvents from './locales/fr/events.json';
import frOrganizations from './locales/fr/organizations.json';
import frSettings from './locales/fr/settings.json';
import frTriggers from './locales/fr/triggers.json';

export const defaultNS = 'common';
export const resources = {
  fr: {
    common: frCommon,
    settings: frSettings,
    dashboard: frDashboard,
    triggers: frTriggers,
    commandPalette: frCommandPalette,
    docs: frDocs,
    events: frEvents,
    organizations: frOrganizations,
  },
  en: {
    common: enCommon,
    settings: enSettings,
    dashboard: enDashboard,
    triggers: enTriggers,
    commandPalette: enCommandPalette,
    docs: enDocs,
    events: enEvents,
    organizations: enOrganizations,
  },
} as const;

i18n.use(initReactI18next).init({
  resources,
  lng: 'en',
  fallbackLng: 'en',
  defaultNS,
  ns: [
    'common',
    'settings',
    'dashboard',
    'triggers',
    'commandPalette',
    'docs',
    'organizations',
    'events',
  ],
  interpolation: {
    escapeValue: false,
  },
  react: {
    useSuspense: false,
  },
});

export default i18n;
