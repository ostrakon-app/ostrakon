import { User, CreditCard, Shield, Bell, KeyRound, Code2, Palette, Calendar, Info, Trash2 } from 'lucide-react';
import React from 'react';

export interface SettingsNavItem {
  path: string;
  titleKey: string;
  icon: React.ReactNode;
}

export interface SettingsNavSection {
  id: string;
  titleKey: string;
  items: SettingsNavItem[];
}

// The plan page only exists when plans are enabled on the instance.
export const PLAN_SETTINGS_PATH = 'plan';

export const SETTINGS_NAVIGATION: SettingsNavSection[] = [
  {
    id: 'account',
    titleKey: 'settings:navigation.account.title',
    items: [
      { path: 'account', titleKey: 'settings:navigation.account.profile', icon: React.createElement(User, { className: 'w-4 h-4' }) },
      { path: PLAN_SETTINGS_PATH, titleKey: 'settings:navigation.account.plan', icon: React.createElement(CreditCard, { className: 'w-4 h-4' }) },
      { path: 'security', titleKey: 'settings:navigation.account.security', icon: React.createElement(Shield, { className: 'w-4 h-4' }) },
      { path: 'notifications', titleKey: 'settings:navigation.account.notifications', icon: React.createElement(Bell, { className: 'w-4 h-4' }) },
    ],
  },
  {
    id: 'developer',
    titleKey: 'settings:navigation.developer.title',
    items: [
      { path: 'api-keys', titleKey: 'settings:navigation.developer.apiKeys', icon: React.createElement(KeyRound, { className: 'w-4 h-4' }) },
      { path: 'playground', titleKey: 'settings:navigation.developer.playground', icon: React.createElement(Code2, { className: 'w-4 h-4' }) },
    ],
  },
  {
    id: 'preferences',
    titleKey: 'settings:navigation.preferences.title',
    items: [
      { path: 'appearance', titleKey: 'settings:navigation.preferences.appearance', icon: React.createElement(Palette, { className: 'w-4 h-4' }) },
      { path: 'date-format', titleKey: 'settings:navigation.preferences.dateFormat', icon: React.createElement(Calendar, { className: 'w-4 h-4' }) },
    ],
  },
  {
    id: 'about',
    titleKey: 'settings:navigation.about.title',
    items: [
      { path: 'about', titleKey: 'settings:navigation.about.about', icon: React.createElement(Info, { className: 'w-4 h-4' }) },
    ],
  },
  {
    id: 'danger',
    titleKey: 'settings:navigation.danger.title',
    items: [
      { path: 'danger', titleKey: 'settings:navigation.danger.deleteAccount', icon: React.createElement(Trash2, { className: 'w-4 h-4' }) },
    ],
  },
];
