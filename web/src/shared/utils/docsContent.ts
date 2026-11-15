// Docs markdown is bundled at build time from the repo docs/ folder (see the
// `@docs` alias in vite.config.ts). The repo docs/ folder stays the single
// source of truth: no copy lives in web/. Feature specs (docs/features/*) are
// internal and deliberately not bundled.
import apiOverviewMarkdown from '@docs/api.md?raw';

const guideModules = import.meta.glob<string>('@docs/guides/*.md', {
  query: '?raw',
  import: 'default',
  eager: true,
});

const slugFromPath = (path: string): string =>
  path.split(/[\\/]/).pop()?.replace(/\.md$/, '') ?? '';

const bySlug = (modules: Record<string, string>): Record<string, string> =>
  Object.fromEntries(
    Object.entries(modules).map(([path, markdown]) => [slugFromPath(path), markdown])
  );

const guideMarkdown = bySlug(guideModules);

export const getGuideMarkdown = (slug: string): string | null => guideMarkdown[slug] ?? null;

export const getApiOverviewMarkdown = (): string => apiOverviewMarkdown;
