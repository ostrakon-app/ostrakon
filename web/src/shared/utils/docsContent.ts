// Docs markdown is bundled at build time from the repo docs/ folder (see the
// `@docs` alias in vite.config.ts). The repo docs/ folder stays the single
// source of truth: no copy lives in web/. Feature specs (docs/features/*) are
// internal and deliberately not bundled.
//
// Guides exist in every language: `<slug>.md` is English (the fallback),
// `<slug>.<lang>.md` is a translation (BEC-285).
import apiOverviewMarkdown from '@docs/api.md?raw';

export type GuideLang = 'en' | 'fr';

export const FALLBACK_GUIDE_LANG: GuideLang = 'en';
export const GUIDE_LANGS: GuideLang[] = ['en', 'fr'];

export type GuideTranslations = Partial<Record<GuideLang, string>>;
export type GuideBundle = Record<string, GuideTranslations>;

const guideModules = import.meta.glob<string>('@docs/guides/*.md', {
  query: '?raw',
  import: 'default',
  eager: true,
});

// `getting-started.md` -> en, `getting-started.fr.md` -> fr.
export const parseGuideFile = (path: string): { slug: string; lang: string } => {
  const file = path.split(/[\\/]/).pop()?.replace(/\.md$/, '') ?? '';
  const dot = file.lastIndexOf('.');
  return dot === -1
    ? { slug: file, lang: FALLBACK_GUIDE_LANG }
    : { slug: file.slice(0, dot), lang: file.slice(dot + 1) };
};

export const buildGuideBundle = (modules: Record<string, string>): GuideBundle => {
  const bundle: GuideBundle = {};
  for (const [path, markdown] of Object.entries(modules)) {
    const { slug, lang } = parseGuideFile(path);
    bundle[slug] = { ...bundle[slug], [lang]: markdown };
  }
  return bundle;
};

// `fr-FR` -> `fr`.
const baseLang = (lang: string): string => lang.split('-')[0].toLowerCase();

export const lookupGuide = (bundle: GuideBundle, slug: string, lang: string): string | null => {
  const translations = bundle[slug];
  if (!translations) return null;
  return (
    translations[baseLang(lang) as GuideLang] ?? translations[FALLBACK_GUIDE_LANG] ?? null
  );
};

const guideBundle = buildGuideBundle(guideModules);

export const getGuideBundle = (): GuideBundle => guideBundle;

export const getGuide = (slug: string, lang: string): string | null =>
  lookupGuide(guideBundle, slug, lang);

export const getApiOverviewMarkdown = (): string => apiOverviewMarkdown;
