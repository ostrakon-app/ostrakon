import { Command } from 'cmdk';
import {
  Search, LayoutDashboard, Compass, Settings, FileText, Plus, KeyRound,
  Moon, Sun, Languages, User, Palette, Shield, Calendar,
} from 'lucide-react';
import React, { useEffect } from 'react';
import { useTranslation } from 'react-i18next';
import { useNavigate } from 'react-router-dom';
import { API_SECTIONS } from '@/shared/constants/docsNavigation';
import { docsUrl } from '@/shared/constants/project';
import { events, track } from '../../../../lib/umami';
import { useLanguage } from '../../../hooks/useLanguage';
import { usePublicTriggersEnabled } from '../../../hooks/usePublicTriggersEnabled';
import { useTheme } from '../../../hooks/useTheme';
import { useCommandPaletteStore } from '../../../stores/commandPaletteStore';
import { useCreateTriggerModalStore } from '../../../stores/createTriggerModalStore';

interface CommandItem {
  id: string;
  name: string;
  icon: React.ReactNode;
  action: () => void;
  keywords?: string[];
}

interface CommandGroup {
  id: string;
  name: string;
  commands: CommandItem[];
}

export const CommandPalette: React.FC = () => {
  const { t } = useTranslation('commandPalette');
  const { isOpen, close } = useCommandPaletteStore();
  const navigate = useNavigate();
  const { availableThemes, setTheme, themeId } = useTheme();
  const { setLanguage, language } = useLanguage();
  const { publicTriggersEnabled } = usePublicTriggersEnabled();
  const openCreateTrigger = useCreateTriggerModalStore((s) => s.open);

  useEffect(() => {
    const handleKeyDown = (e: KeyboardEvent) => {
      if ((e.metaKey || e.ctrlKey) && e.key === 'k') {
        e.preventDefault();
        const store = useCommandPaletteStore.getState();
        if (!store.isOpen) track(events.cmdPaletteOpen);
        store.toggle();
      }
    };

    document.addEventListener('keydown', handleKeyDown);
    return () => document.removeEventListener('keydown', handleKeyDown);
  }, []);

  const handleSelect = (action: () => void) => {
    action();
    close();
  };

  const commandGroups: CommandGroup[] = [
    {
      id: 'navigation',
      name: t('groups.navigation'),
      commands: [
        {
          id: 'dashboard',
          name: t('commands.dashboard'),
          icon: <LayoutDashboard className="w-5 h-5" />,
          action: () => navigate('/dashboard'),
          keywords: ['home', 'accueil'],
        },
        ...(publicTriggersEnabled
          ? [
              {
                id: 'explore',
                name: t('commands.explore'),
                icon: <Compass className="w-5 h-5" />,
                action: () => navigate('/explore'),
                keywords: ['browse', 'parcourir'],
              },
            ]
          : []),
        {
          id: 'settings',
          name: t('commands.settings'),
          icon: <Settings className="w-5 h-5" />,
          action: () => navigate('/settings'),
          keywords: ['preferences', 'paramètres'],
        },
        {
          id: 'docs',
          name: t('commands.docs'),
          icon: <FileText className="w-5 h-5" />,
          action: () => window.open(docsUrl(language), '_blank', 'noopener,noreferrer'),
          keywords: ['documentation', 'help', 'aide'],
        },
      ],
    },
    {
      id: 'actions',
      name: t('groups.actions'),
      commands: [
        {
          id: 'create-trigger',
          name: t('commands.createTrigger'),
          icon: <Plus className="w-5 h-5" />,
          action: () => openCreateTrigger(),
          keywords: ['new', 'nouveau'],
        },
        {
          id: 'create-key',
          name: t('commands.createApiKey'),
          icon: <KeyRound className="w-5 h-5" />,
          action: () => navigate('/create-key'),
          keywords: ['api', 'token'],
        },
      ],
    },
    {
      id: 'themes',
      name: t('groups.themes'),
      commands: availableThemes.map((theme) => ({
        id: `theme-${theme.id}`,
        name: theme.name,
        icon: theme.category === 'dark' ? <Moon className="w-5 h-5" /> : <Sun className="w-5 h-5" />,
        action: () => setTheme(theme.id),
        keywords: ['theme', 'thème', theme.id],
      })),
    },
    {
      id: 'language',
      name: t('groups.language'),
      commands: [
        {
          id: 'lang-en',
          name: 'English',
          icon: <Languages className="w-5 h-5" />,
          action: () => setLanguage('en'),
          keywords: ['anglais'],
        },
        {
          id: 'lang-fr',
          name: 'Français',
          icon: <Languages className="w-5 h-5" />,
          action: () => setLanguage('fr'),
          keywords: ['french'],
        },
      ],
    },
    {
      id: 'settings-quick',
      name: t('groups.settingsQuick'),
      commands: [
        {
          id: 'settings-account',
          name: t('commands.settingsAccount'),
          icon: <User className="w-5 h-5" />,
          action: () => navigate('/settings/account'),
          keywords: ['compte', 'profile'],
        },
        {
          id: 'settings-appearance',
          name: t('commands.settingsAppearance'),
          icon: <Palette className="w-5 h-5" />,
          action: () => navigate('/settings/appearance'),
          keywords: ['apparence', 'theme'],
        },
        {
          id: 'settings-security',
          name: t('commands.settingsSecurity'),
          icon: <Shield className="w-5 h-5" />,
          action: () => navigate('/settings/security'),
          keywords: ['sécurité', 'password'],
        },
        {
          id: 'settings-api-keys',
          name: t('commands.settingsApiKeys'),
          icon: <KeyRound className="w-5 h-5" />,
          action: () => navigate('/settings/api-keys'),
          keywords: ['api', 'keys', 'clés'],
        },
        {
          id: 'settings-date-format',
          name: t('commands.settingsDateFormat'),
          icon: <Calendar className="w-5 h-5" />,
          action: () => navigate('/settings/date-format'),
          keywords: ['date', 'format', 'time'],
        },
      ],
    },
    {
      id: 'docs-api',
      name: t('groups.docsApi'),
      commands: API_SECTIONS.map((section) => ({
        id: `api-${section.tag}`,
        name: section.title,
        icon: section.icon,
        action: () => navigate(`/docs/api/${encodeURIComponent(section.tag)}`),
        keywords: ['docs', 'documentation', 'api', 'reference', section.tag.toLowerCase()],
      })),
    },
  ];

  if (!isOpen) return null;

  return (
    <div
      role="dialog"
      aria-modal="true"
      aria-label={t('title')}
      className="fixed inset-0 z-50 flex items-start justify-center pt-[20vh] bg-background/80 backdrop-blur-sm"
    >
      <Command
        className="w-full max-w-lg bg-surface rounded-xl border border-border overflow-hidden"
        onKeyDown={(e) => {
          if (e.key === 'Escape') {
            close();
          }
        }}
      >
        <div className="flex items-center gap-2 px-4 py-3 border-b border-border">
          <Search className="w-4 h-4 text-text-secondary" />
          <Command.Input
            autoFocus
            placeholder={t('placeholder')}
            className="flex-1 bg-transparent text-text-primary placeholder:text-text-secondary outline-none"
          />
          <kbd className="px-2 py-1 text-xs bg-surface-hover rounded border border-border text-text-secondary">
            {t('esc')}
          </kbd>
        </div>

        <Command.List className="max-h-80 overflow-y-auto p-2">
          <Command.Empty className="py-6 text-center text-text-secondary">
            {t('noResults')}
          </Command.Empty>

          {commandGroups.map((group) => (
            <Command.Group
              key={group.id}
              heading={group.name}
              className="[&_[cmdk-group-heading]]:px-2 [&_[cmdk-group-heading]]:py-1.5 [&_[cmdk-group-heading]]:text-xs [&_[cmdk-group-heading]]:font-medium [&_[cmdk-group-heading]]:text-text-secondary"
            >
              {group.commands.map((command) => (
                <Command.Item
                  key={command.id}
                  value={`${command.name} ${command.keywords?.join(' ') || ''}`}
                  onSelect={() => handleSelect(command.action)}
                  className="flex items-center gap-3 px-2 py-2 rounded-sm cursor-pointer text-text-primary data-[selected=true]:bg-primary/15 data-[selected=true]:ring-1 data-[selected=true]:ring-inset data-[selected=true]:ring-primary/60"
                >
                  <span className="text-text-secondary">
                    {command.icon}
                  </span>
                  <span>{command.name}</span>
                  {command.id === `theme-${themeId}` && (
                    <span className="ml-auto text-xs text-primary-text">{t('current')}</span>
                  )}
                  {command.id === `lang-${language}` && (
                    <span className="ml-auto text-xs text-primary-text">{t('current')}</span>
                  )}
                </Command.Item>
              ))}
            </Command.Group>
          ))}
        </Command.List>

        <div className="flex items-center justify-between px-4 py-2 border-t border-border text-xs text-text-secondary">
          <div className="flex items-center gap-4">
            <span className="flex items-center gap-1">
              <kbd className="px-1.5 py-0.5 bg-surface-hover rounded border border-border">↑</kbd>
              <kbd className="px-1.5 py-0.5 bg-surface-hover rounded border border-border">↓</kbd>
              {t('navigate')}
            </span>
            <span className="flex items-center gap-1">
              <kbd className="px-1.5 py-0.5 bg-surface-hover rounded border border-border">↵</kbd>
              {t('select')}
            </span>
          </div>
          <span className="flex items-center gap-1">
            <kbd className="px-1.5 py-0.5 bg-surface-hover rounded border border-border">{t('ctrl')}</kbd>
            <kbd className="px-1.5 py-0.5 bg-surface-hover rounded border border-border">{t('keyK')}</kbd>
            {t('toggle')}
          </span>
        </div>
      </Command>
    </div>
  );
};
