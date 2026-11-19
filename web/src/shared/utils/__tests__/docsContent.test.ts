import openApiRaw from '@docs/openapi.json?raw';
import {
  buildGuideBundle,
  FALLBACK_GUIDE_LANG,
  getApiOverviewMarkdown,
  getGuide,
  getGuideBundle,
  GUIDE_LANGS,
  lookupGuide,
  parseGuideFile,
  type GuideLang,
} from '../docsContent';

const GUIDE_SLUGS = [
  'api-keys',
  'authentication',
  'cli',
  'events',
  'getting-started',
  'groups',
  'triggers',
  'troubleshooting',
];
const CANONICAL_HOST = 'https://ostrakon.dev/api/v1';

// Tokens that were wrong against the API (BEC-279) and must not come back.
// `allowed` strips a legitimate "this does not exist" sentence before matching.
const DEPRECATED: { name: string; pattern: RegExp; allowed?: Record<string, string[]> }[] = [
  { name: 'fake host', pattern: /becounted\.io|api\.example\.com/ },
  { name: 'accountId', pattern: /\baccountId\b/ },
  { name: 'refreshToken', pattern: /\brefreshToken\b/ },
  { name: 'eventMode', pattern: /\beventMode\b/ },
  { name: 'isPublic', pattern: /\bisPublic\b/ },
  { name: 'newOwnerId', pattern: /\bnewOwnerId\b/ },
  { name: 'camelCase JSON key', pattern: /"(triggerId|createdAt|thisWeek|thisMonth)"\s*:/ },
  { name: 'onmessage property', pattern: /\.onmessage\b|\bonmessage\s*=/ },
  { name: 'stats SSE event', pattern: /"type":\s*"stats"/ },
  { name: 'fake key format', pattern: /key_abc123|sk_live_/ },
  { name: 'operator command', pattern: /audit orphans/ },
  {
    name: 'Retry-After',
    pattern: /Retry-After/,
    allowed: { troubleshooting: ['pas de header `Retry-After`', 'no `Retry-After` header'] },
  },
];

const guide = (slug: string, lang: GuideLang): string => getGuide(slug, lang) ?? '';

const openApiRoutes = (): Set<string> => {
  const spec = JSON.parse(openApiRaw) as { paths: Record<string, Record<string, unknown>> };
  const routes = new Set<string>();
  for (const [path, methods] of Object.entries(spec.paths)) {
    for (const method of Object.keys(methods)) {
      routes.add(`${method.toUpperCase()} ${path === '/health' ? path : `/api/v1${path}`}`);
    }
  }
  return routes;
};

const apiMdRoutes = (): Set<string> => {
  const found = new Set<string>();
  const re = /`(GET|POST|PUT|PATCH|DELETE) (\/(?:api\/v1|health|metrics|swagger)[^`\s?]*)`/g;
  for (const m of getApiOverviewMarkdown().matchAll(re)) {
    found.add(`${m[1]} ${m[2].replace(/:([A-Za-z]+)/g, '{$1}')}`);
  }
  return found;
};

describe.each(GUIDE_LANGS)('docs freshness guard (BEC-279), %s', (lang) => {
  it.each(GUIDE_SLUGS)('guide %s has no deprecated token', (slug) => {
    for (const { name, pattern, allowed } of DEPRECATED) {
      let text = guide(slug, lang);
      for (const phrase of allowed?.[slug] ?? []) text = text.split(phrase).join('');
      expect({ slug, name, hit: pattern.test(text) }).toEqual({ slug, name, hit: false });
    }
  });

  it.each(GUIDE_SLUGS)('guide %s only links the canonical host', (slug) => {
    const text = guide(slug, lang);
    const hosts = (text.match(/https?:\/\/[^/\s"'`)]+/g) ?? ([] as string[])).filter(
      (h) => !h.includes('github.com')
    );
    expect(hosts.filter((h) => h !== 'https://ostrakon.dev')).toEqual([]);
    expect(text).toContain(CANONICAL_HOST);
  });

  it('uses the real field names', () => {
    expect(guide('getting-started', lang)).toContain('account_id');
    expect(guide('authentication', lang)).toContain('account_id');
    expect(guide('authentication', lang)).toContain('"refresh_token"');
    expect(guide('troubleshooting', lang)).toContain('"refresh_token"');
    expect(guide('triggers', lang)).toContain('event_mode');
    expect(guide('triggers', lang)).toContain('"visibility": "public"');
    expect(guide('triggers', lang)).toContain('target_type');
  });

  it('creates triggers with a manage key, not a read/hit one', () => {
    expect(guide('getting-started', lang)).toContain('"scopes": ["trigger:manage:*"]');
  });

  it('shows SSE with named messages', () => {
    const events = guide('events', lang);
    expect(events).toContain("addEventListener('event'");
    expect(events).toContain("addEventListener('heartbeat'");
    expect(events).toContain('connected');
  });

  it('tells API key users that sending events needs trigger:hit, not trigger:write', () => {
    for (const slug of ['api-keys', 'getting-started']) {
      expect(guide(slug, lang)).not.toContain('events:write');
    }
    const apiKeys = guide('api-keys', lang);
    expect(apiKeys).toContain('trigger:hit:*');
    expect(apiKeys).not.toMatch(/trigger:write:\*`\s*\|\s*(Créer des événements|Create events)/);
  });
});

describe('docs freshness guard (BEC-279), api.md', () => {
  it('lists every route of the OpenAPI spec and no other', () => {
    const spec = openApiRoutes();
    const doc = apiMdRoutes();
    const rootOnly = new Set(['GET /metrics', 'GET /swagger/*']);
    expect([...spec].filter((r) => !doc.has(r))).toEqual([]);
    expect([...doc].filter((r) => !spec.has(r) && !rootOnly.has(r))).toEqual([]);
    expect(getApiOverviewMarkdown()).toContain(CANONICAL_HOST);
  });
});

// Fenced code blocks, in order, with their info string.
const codeBlocks = (markdown: string): string[] =>
  [...markdown.matchAll(/^```[^\n]*\n[\s\S]*?^```$/gm)].map((m) => m[0]);

const headings = (markdown: string): string[] => {
  // Skip fenced blocks (shell comments start with #).
  const prose = markdown.replace(/^```[^\n]*\n[\s\S]*?^```$/gm, '');
  return [...prose.matchAll(/^(#{1,6}) /gm)].map((m) => m[1]);
};

const tableRows = (markdown: string): number => (markdown.match(/^\|/gm) ?? []).length;

describe('guide translations (BEC-285)', () => {
  it('every guide slug has every language, and no orphan file exists', () => {
    const bundle = getGuideBundle();
    expect(Object.keys(bundle).sort()).toEqual([...GUIDE_SLUGS].sort());
    for (const slug of GUIDE_SLUGS) {
      expect({ slug, langs: Object.keys(bundle[slug]).sort() }).toEqual({
        slug,
        langs: [...GUIDE_LANGS].sort(),
      });
    }
  });

  it.each(GUIDE_SLUGS)('guide %s keeps the same structure in both languages', (slug) => {
    const en = guide(slug, 'en');
    const fr = guide(slug, 'fr');
    expect(en).not.toBe(fr);
    expect(headings(fr)).toEqual(headings(en));
    expect(tableRows(fr)).toBe(tableRows(en));
  });

  it.each(GUIDE_SLUGS)('guide %s has identical code blocks in both languages', (slug) => {
    expect(codeBlocks(guide(slug, 'fr'))).toEqual(codeBlocks(guide(slug, 'en')));
  });

  it('serves the guide matching the language', () => {
    expect(getGuide('getting-started', 'en')).toContain('## Prerequisites');
    expect(getGuide('getting-started', 'fr')).toContain('## Prérequis');
    expect(getGuide('getting-started', 'fr-FR')).toContain('## Prérequis');
  });
});

describe('docsContent', () => {
  it('parses guide file names', () => {
    expect(parseGuideFile('/docs/guides/cli.md')).toEqual({ slug: 'cli', lang: 'en' });
    expect(parseGuideFile('/docs/guides/api-keys.fr.md')).toEqual({ slug: 'api-keys', lang: 'fr' });
  });

  it('bundles the CLI guide', () => {
    expect(getGuide('cli', 'en')).toContain('bctl');
  });

  it('returns null for an unknown guide', () => {
    expect(getGuide('does-not-exist', 'en')).toBeNull();
  });

  it('falls back to English for an unsupported language', () => {
    expect(getGuide('getting-started', 'xx')).toBe(getGuide('getting-started', 'en'));
  });

  it('falls back to English when a translation is missing', () => {
    const bundle = buildGuideBundle({
      '/docs/guides/a.md': 'english a',
      '/docs/guides/a.fr.md': 'francais a',
      '/docs/guides/b.md': 'english b',
    });
    expect(lookupGuide(bundle, 'a', 'fr')).toBe('francais a');
    expect(lookupGuide(bundle, 'b', 'fr')).toBe('english b');
    expect(lookupGuide(bundle, 'b', 'xx')).toBe('english b');
    expect(lookupGuide(bundle, 'c', 'fr')).toBeNull();
    expect(FALLBACK_GUIDE_LANG).toBe('en');
  });

  it('bundles the repo API overview markdown', () => {
    expect(getApiOverviewMarkdown()).toContain('# API Overview');
  });
});
