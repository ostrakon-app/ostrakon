import { useMemo } from 'react';
import { useTranslation } from 'react-i18next';
import { useLocation } from 'react-router-dom';
import { API_SECTIONS } from '@/shared/constants/docsNavigation';
import { SETTINGS_NAVIGATION } from '@/shared/constants/settingsNavigation';
import { useGroup, useGroups } from './useGroups';
import { usePublicTrigger } from './usePublicTriggers';
import { usePublicTriggersEnabled } from './usePublicTriggersEnabled';
import { useTenant } from './useTenants';
import { useTriggers } from './useTriggers';

export interface BreadcrumbItem {
  label: string;
  path?: string;
}

const SETTINGS_ITEMS = SETTINGS_NAVIGATION.flatMap((section) => section.items);

// Route params reach the hook still percent-encoded, and a malformed sequence
// would throw during render — there is no error boundary above the shell.
const decodeParam = (value: string): string => {
  try {
    return decodeURIComponent(value);
  } catch {
    return value;
  }
};

/**
 * Route-derived breadcrumb trail. The route is the only source of truth: no
 * page writes into a store, so a trail can never survive a navigation.
 *
 * Entity names come from the exact query entries the sidebar and pages already
 * fetch, so the shell never adds a request nor keeps an unused key alive.
 * While a name is still loading the crumb is emitted with an empty label;
 * `Breadcrumbs` drops empty crumbs rather than showing a stale name.
 */
export function useBreadcrumbs(): BreadcrumbItem[] {
  const { t } = useTranslation('common');
  const { pathname } = useLocation();

  const [root, param, sub] = useMemo(
    () => pathname.split('/').filter(Boolean),
    [pathname],
  );

  // Each query is disabled until its route segment is present.
  const { data: group } = useGroup(root === 'group' ? (param ?? '') : '');
  const { data: groups = [] } = useGroups();
  const { data: triggers = [] } = useTriggers();
  // The public route shows a disabled state when the instance turns the feature
  // off, and none before the answer is known.
  const { publicTriggersEnabled, ready: featuresReady } = usePublicTriggersEnabled();
  const { data: publicTrigger } = usePublicTrigger(
    root === 'explore' && featuresReady && publicTriggersEnabled ? (param ?? '') : '',
  );
  const { data: tenant } = useTenant(root === 'orgs' ? (param ?? '') : '');

  const trigger = root === 'trigger' ? triggers.find((entry) => entry.id === param) : undefined;

  return useMemo(() => {
    switch (root) {
      case 'events':
        return [{ label: t('nav.events') }];

      case 'explore':
        return param
          ? [{ label: t('nav.explore'), path: '/explore' }, { label: publicTrigger?.name ?? '' }]
          : [{ label: t('nav.explore') }];

      case 'orgs':
        return param
          ? [{ label: t('nav.organizations'), path: '/orgs' }, { label: tenant?.name ?? '' }]
          : [{ label: t('nav.organizations') }];

      case 'group':
        if (!param) return [];
        return sub === 'settings'
          ? [{ label: group?.name ?? '', path: `/group/${param}` }, { label: t('nav.settings') }]
          : [{ label: group?.name ?? '' }];

      case 'trigger': {
        if (!param) return [];
        const parent = trigger?.groupId
          ? groups.find((entry) => entry.id === trigger.groupId)
          : undefined;
        return [
          ...(parent ? [{ label: parent.name, path: `/group/${parent.id}` }] : []),
          { label: trigger?.name ?? '' },
        ];
      }

      case 'docs': {
        const docsCrumb = { label: t('nav.docs'), path: '/docs' };
        if (!param) return [{ label: t('nav.docs') }];
        if (param === 'api-overview') {
          return [docsCrumb, { label: t('docs:sidebar.apiReference') }];
        }
        if (param === 'api' && sub) {
          const tag = decodeParam(sub);
          const section = API_SECTIONS.find((entry) => entry.tag === tag);
          return [
            docsCrumb,
            {
              label: section
                ? t(`docs:sidebar.apiSections.${section.tag}`, { defaultValue: section.title })
                : tag,
            },
          ];
        }
        if (param === 'schemas') {
          return [docsCrumb, { label: t('docs:sidebar.schemas') }];
        }
        return [{ label: t('nav.docs') }];
      }

      case 'settings': {
        const item = SETTINGS_ITEMS.find((entry) => entry.path === param);
        return item
          ? [{ label: t('nav.settings'), path: '/settings' }, { label: t(item.titleKey) }]
          : [{ label: t('nav.settings') }];
      }

      default:
        return [];
    }
  }, [root, param, sub, group, trigger, groups, publicTrigger, tenant, t]);
}
