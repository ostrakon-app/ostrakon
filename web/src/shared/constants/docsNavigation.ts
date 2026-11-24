import {
  Rocket, Lock, KeyRound, Zap, Waves,
  LogIn, Building2, Users, Mail, Share2, Globe, Settings,
  Activity, Layers, HelpCircle, Terminal, LayoutDashboard, UserCog,
} from 'lucide-react';
import React from 'react';

export interface GuideItem {
  slug: string;
  title: string;
  icon: React.ReactNode;
}

export interface ApiSection {
  tag: string;
  title: string;
  icon: React.ReactNode;
}

export const GUIDES: GuideItem[] = [
  { slug: 'getting-started', title: 'Getting Started', icon: React.createElement(Rocket, { className: 'w-5 h-5' }) },
  { slug: 'authentication', title: 'Authentication', icon: React.createElement(Lock, { className: 'w-5 h-5' }) },
  { slug: 'api-keys', title: 'API Keys', icon: React.createElement(KeyRound, { className: 'w-5 h-5' }) },
  { slug: 'triggers', title: 'Triggers & Events', icon: React.createElement(Zap, { className: 'w-5 h-5' }) },
  { slug: 'events', title: 'Real-time Events', icon: React.createElement(Waves, { className: 'w-5 h-5' }) },
  { slug: 'groups', title: 'Groups', icon: React.createElement(Layers, { className: 'w-5 h-5' }) },
  { slug: 'tenants', title: 'Teams & organizations', icon: React.createElement(Building2, { className: 'w-5 h-5' }) },
  { slug: 'panes', title: 'Panes', icon: React.createElement(LayoutDashboard, { className: 'w-5 h-5' }) },
  { slug: 'cli', title: 'CLI (ostra)', icon: React.createElement(Terminal, { className: 'w-5 h-5' }) },
  { slug: 'troubleshooting', title: 'Troubleshooting', icon: React.createElement(HelpCircle, { className: 'w-5 h-5' }) },
];

export const API_SECTIONS: ApiSection[] = [
  { tag: 'Auth', title: 'Authentication', icon: React.createElement(LogIn, { className: 'w-5 h-5' }) },
  { tag: 'API Keys', title: 'API Keys', icon: React.createElement(KeyRound, { className: 'w-5 h-5' }) },
  { tag: 'Triggers', title: 'Triggers', icon: React.createElement(Zap, { className: 'w-5 h-5' }) },
  { tag: 'Events', title: 'Events', icon: React.createElement(Activity, { className: 'w-5 h-5' }) },
  { tag: 'Groups', title: 'Groups', icon: React.createElement(Layers, { className: 'w-5 h-5' }) },
  { tag: 'Panes', title: 'Explore panes', icon: React.createElement(LayoutDashboard, { className: 'w-5 h-5' }) },
  { tag: 'Account', title: 'Account', icon: React.createElement(UserCog, { className: 'w-5 h-5' }) },
  { tag: 'Tenants', title: 'Organizations', icon: React.createElement(Building2, { className: 'w-5 h-5' }) },
  { tag: 'Tenant Members', title: 'Team Members', icon: React.createElement(Users, { className: 'w-5 h-5' }) },
  { tag: 'Tenant Invitations', title: 'Invitations', icon: React.createElement(Mail, { className: 'w-5 h-5' }) },
  { tag: 'Sharing', title: 'Sharing & Access', icon: React.createElement(Share2, { className: 'w-5 h-5' }) },
  { tag: 'Public', title: 'Public API', icon: React.createElement(Globe, { className: 'w-5 h-5' }) },
  { tag: 'SSE', title: 'Real-time Streaming', icon: React.createElement(Waves, { className: 'w-5 h-5' }) },
  { tag: 'System', title: 'System', icon: React.createElement(Settings, { className: 'w-5 h-5' }) },
];
