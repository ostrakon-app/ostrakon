import openApiRaw from '@docs/openapi.json?raw';
import { API_SECTIONS } from '@/shared/constants/docsNavigation';
import enDocs from '@/shared/i18n/locales/en/docs.json';
import frDocs from '@/shared/i18n/locales/fr/docs.json';
import { parseOpenAPISpec, type SwaggerSpec } from '../openApiParser';

const HTTP_METHODS = ['get', 'post', 'put', 'delete', 'patch'] as const;

const spec = JSON.parse(openApiRaw) as SwaggerSpec;
const parsed = parseOpenAPISpec(spec);

// Every (method, path) the spec declares, independent of the parser.
const specOperations = Object.entries(spec.paths).flatMap(([path, item]) =>
  Object.keys(item).map((method) => `${method} ${path}`),
);

describe('parseOpenAPISpec on the real docs/openapi.json', () => {
  it('only declares methods the parser handles', () => {
    for (const operation of specOperations) {
      expect(HTTP_METHODS).toContain(operation.split(' ')[0]);
    }
  });

  it('parses every (method, path) pair of the spec, none dropped', () => {
    const parsedOperations = parsed.endpoints.map((e) => `${e.method} ${e.path}`);

    expect(parsedOperations.sort()).toEqual([...specOperations].sort());
    expect(new Set(parsed.endpoints.map((e) => e.id)).size).toBe(parsed.endpoints.length);
  });

  it('shows /health at the host root and keeps the basePath on every other path', () => {
    const health = parsed.endpoints.find((e) => e.path === '/health');
    expect(health?.fullPath).toBe('/health');

    for (const endpoint of parsed.endpoints.filter((e) => e.path !== '/health')) {
      expect(endpoint.fullPath).toBe(`${spec.basePath}${endpoint.path}`);
    }
  });

  it('parses every definition', () => {
    expect(parsed.schemas.size).toBe(Object.keys(spec.definitions).length);
  });

  it('includes the groups, events and sessions endpoints', () => {
    const has = (method: string, path: string) =>
      parsed.endpoints.some((e) => e.method === method && e.path === path);

    expect(has('get', '/groups')).toBe(true);
    expect(has('get', '/groups/{id}/geo')).toBe(true);
    expect(has('get', '/events/breakdown')).toBe(true);
    expect(has('get', '/events/facets')).toBe(true);
    expect(has('get', '/auth/sessions')).toBe(true);
    expect(has('delete', '/auth/account')).toBe(true);
  });

  it('gives every endpoint a summary, a tag and at least one response', () => {
    for (const endpoint of parsed.endpoints) {
      expect(endpoint.summary, `${endpoint.method} ${endpoint.path}`).toBeTruthy();
      expect(endpoint.tags.length).toBeGreaterThan(0);
      expect(endpoint.responses.length).toBeGreaterThan(0);
    }
  });

  it('keeps the shape of a new endpoint (params, response schema)', () => {
    const breakdown = parsed.endpoints.find((e) => e.method === 'get' && e.path === '/events/breakdown');

    expect(breakdown?.tags).toEqual(['Events']);
    expect(breakdown?.parameters.length).toBeGreaterThan(0);
    expect(breakdown?.responses.find((r) => r.code === '200')?.schema).toBeDefined();
  });

  it('has a sidebar section, en and fr labels for every tag, so each route is reachable', () => {
    const sectionTags = API_SECTIONS.map((s) => s.tag);

    for (const tag of parsed.tags) {
      expect(sectionTags, `API_SECTIONS lacks tag ${tag}`).toContain(tag);
      for (const docs of [enDocs, frDocs]) {
        const dict = docs.sidebar.apiSections as Record<string, string>;
        const desc = docs.api.tagDescriptions as Record<string, string>;
        expect(dict[tag], `sidebar.apiSections.${tag}`).toBeTruthy();
        expect(desc[tag], `api.tagDescriptions.${tag}`).toBeTruthy();
      }
    }
  });
});
