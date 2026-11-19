import openApiRaw from '@docs/openapi.json?raw';
import { getApiOverviewMarkdown, getGuideMarkdown } from '../docsContent';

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
    allowed: { troubleshooting: ['pas de header `Retry-After`'] },
  },
];

const guide = (slug: string): string => getGuideMarkdown(slug) ?? '';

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

describe('docs freshness guard (BEC-279)', () => {
  it.each(GUIDE_SLUGS)('guide %s has no deprecated token', (slug) => {
    for (const { name, pattern, allowed } of DEPRECATED) {
      let text = guide(slug);
      for (const phrase of allowed?.[slug] ?? []) text = text.split(phrase).join('');
      expect({ slug, name, hit: pattern.test(text) }).toEqual({ slug, name, hit: false });
    }
  });

  it.each(GUIDE_SLUGS)('guide %s only links the canonical host', (slug) => {
    const hosts = (guide(slug).match(/https?:\/\/[^/\s"'`)]+/g) ?? ([] as string[])).filter(
      (h) => !h.includes('github.com')
    );
    expect(hosts.filter((h) => h !== 'https://ostrakon.dev')).toEqual([]);
    expect(guide(slug)).toContain(CANONICAL_HOST);
  });

  it('uses the real field names', () => {
    expect(guide('getting-started')).toContain('account_id');
    expect(guide('authentication')).toContain('account_id');
    expect(guide('authentication')).toContain('"refresh_token"');
    expect(guide('troubleshooting')).toContain('"refresh_token"');
    expect(guide('triggers')).toContain('event_mode');
    expect(guide('triggers')).toContain('"visibility": "public"');
    expect(guide('triggers')).toContain('target_type');
  });

  it('creates triggers with a manage key, not a read/hit one', () => {
    expect(guide('getting-started')).toContain('"scopes": ["trigger:manage:*"]');
  });

  it('shows SSE with named messages', () => {
    const events = guide('events');
    expect(events).toContain("addEventListener('event'");
    expect(events).toContain('addEventListener(\'heartbeat\'');
    expect(events).toContain('connected');
  });

  it('api.md lists every route of the OpenAPI spec and no other', () => {
    const spec = openApiRoutes();
    const doc = apiMdRoutes();
    const rootOnly = new Set(['GET /metrics', 'GET /swagger/*']);
    expect([...spec].filter((r) => !doc.has(r))).toEqual([]);
    expect([...doc].filter((r) => !spec.has(r) && !rootOnly.has(r))).toEqual([]);
    expect(getApiOverviewMarkdown()).toContain(CANONICAL_HOST);
  });
});

describe('docsContent', () => {
  it('bundles the repo guides markdown', () => {
    const markdown = getGuideMarkdown('getting-started');

    expect(markdown).toContain('# Getting Started');
    expect(markdown).toContain('## Prérequis');
  });

  it('bundles the CLI guide', () => {
    expect(getGuideMarkdown('cli')).toContain('bctl');
  });

  it('tells API key users that sending events needs trigger:hit, not trigger:write', () => {
    for (const slug of ['api-keys', 'getting-started']) {
      const markdown = getGuideMarkdown(slug) ?? '';
      expect(markdown).not.toContain('events:write');
    }
    const apiKeys = getGuideMarkdown('api-keys') ?? '';
    expect(apiKeys).toContain('trigger:hit:*');
    expect(apiKeys).not.toMatch(/trigger:write:\*`\s*\|\s*Créer des événements/);
  });

  it('returns null for an unknown guide', () => {
    expect(getGuideMarkdown('does-not-exist')).toBeNull();
  });

  it('bundles the repo API overview markdown', () => {
    expect(getApiOverviewMarkdown()).toContain('# API Overview');
  });
});
