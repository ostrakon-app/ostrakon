import openApiRaw from '@docs/openapi.json?raw';
import { buildCurlExample } from '../curlExample';
import { parseOpenAPISpec, type ParsedEndpoint, type SwaggerSpec } from '../openApiParser';

const parsed = parseOpenAPISpec(JSON.parse(openApiRaw) as SwaggerSpec);
const ORIGIN = 'https://counter.example.org';

const find = (method: string, path: string): ParsedEndpoint => {
  const endpoint = parsed.endpoints.find((e) => e.method === method && e.path === path);
  if (!endpoint) throw new Error(`${method} ${path} not in docs/openapi.json`);
  return endpoint;
};

describe('buildCurlExample', () => {
  it('uses the full URL on the instance origin', () => {
    expect(buildCurlExample(find('get', '/auth/me'), ORIGIN)).toContain(`"${ORIGIN}/api/v1/auth/me"`);
    expect(buildCurlExample(find('get', '/health'), ORIGIN)).toContain(`"${ORIGIN}/health"`);
  });

  it.each([
    ['get', '/auth/me'],
    ['get', '/keys'],
    ['get', '/account/usage'],
    ['delete', '/auth/account'],
  ] as const)('sends the JWT in Authorization for the JWT-only %s %s', (method, path) => {
    const curl = buildCurlExample(find(method, path), ORIGIN);
    expect(curl).toContain('-H "Authorization: Bearer YOUR_ACCESS_TOKEN"');
    expect(curl).not.toContain('X-API-Key');
  });

  it.each([
    ['get', '/events'],
    ['post', '/triggers'],
    ['get', '/stats'],
  ] as const)('sends X-API-Key for %s %s, which accepts a key', (method, path) => {
    const curl = buildCurlExample(find(method, path), ORIGIN);
    expect(curl).toContain('-H "X-API-Key: YOUR_API_KEY"');
    expect(curl).not.toContain('Authorization');
  });

  it('sends no credential to a public endpoint', () => {
    const curl = buildCurlExample(find('get', '/public/stats'), ORIGIN);
    expect(curl).not.toContain('X-API-Key');
    expect(curl).not.toContain('Authorization');
  });

  it('adds a JSON body header when the operation takes a body', () => {
    const curl = buildCurlExample(find('post', '/keys'), ORIGIN);
    expect(curl).toContain('-H "Content-Type: application/json"');
    expect(curl).toContain("-d '{}'");
  });

  it('derives the header from the security definition of the spec, not from a scheme name', () => {
    const spec: SwaggerSpec = {
      swagger: '2.0',
      info: { title: 't', description: '', version: '1' },
      host: '',
      basePath: '/api/v1',
      definitions: {},
      securityDefinitions: { Custom: { type: 'apiKey', name: 'X-Custom', in: 'header' } },
      paths: { '/x': { get: { summary: 's', description: '', tags: [], responses: {}, security: [{ Custom: [] }] } } },
    };
    const [endpoint] = parseOpenAPISpec(spec).endpoints;
    expect(buildCurlExample(endpoint, ORIGIN)).toContain('-H "X-Custom: YOUR_API_KEY"');
  });
});
