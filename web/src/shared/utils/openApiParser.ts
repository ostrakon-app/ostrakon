// Types for Swagger 2.0 specification
export interface SwaggerSpec {
  swagger: string;
  info: {
    title: string;
    description: string;
    version: string;
  };
  host: string;
  basePath: string;
  paths: Record<string, PathItem>;
  definitions: Record<string, SchemaDefinition>;
  securityDefinitions?: Record<string, SecurityDefinition>;
}

export interface PathItem {
  get?: Operation;
  post?: Operation;
  put?: Operation;
  delete?: Operation;
  patch?: Operation;
}

export interface Operation {
  summary: string;
  description: string;
  tags: string[];
  parameters?: Parameter[];
  responses: Record<string, Response>;
  security?: Array<Record<string, string[]>>;
  consumes?: string[];
  produces?: string[];
}

export interface Parameter {
  name: string;
  in: 'query' | 'path' | 'body' | 'header';
  description?: string;
  required?: boolean;
  type?: string;
  schema?: SchemaRef;
}

export interface SchemaRef {
  $ref?: string;
  type?: string;
  items?: SchemaRef;
  properties?: Record<string, SchemaProperty>;
}

export interface SchemaProperty {
  type?: string;
  description?: string;
  $ref?: string;
  items?: SchemaRef;
  example?: unknown;
}

export interface SchemaDefinition {
  type: string;
  properties?: Record<string, SchemaProperty>;
  required?: string[];
  example?: unknown;
}

export interface Response {
  description: string;
  schema?: SchemaRef;
}

export interface SecurityDefinition {
  type: string;
  name?: string;
  in?: string;
  description?: string;
}

// Parsed types for easier consumption
export interface ParsedEndpoint {
  id: string;
  path: string;
  /** Real URL path: basePath + path, except for ROOT_PATHS. */
  fullPath: string;
  method: 'get' | 'post' | 'put' | 'delete' | 'patch';
  summary: string;
  description: string;
  tags: string[];
  parameters: Parameter[];
  requestBody?: {
    schema: SchemaRef;
    required: boolean;
  };
  responses: Array<{
    code: string;
    description: string;
    schema?: SchemaRef;
  }>;
  security: string[];
  /** Name of the header that carries the credential (from securityDefinitions), or null for public endpoints. */
  authHeader: string | null;
}

export interface ParsedSchema {
  name: string;
  type: string;
  properties: Array<{
    name: string;
    type: string;
    description?: string;
    required: boolean;
    ref?: string;
  }>;
  example?: unknown;
}

export interface ParsedSpec {
  info: {
    title: string;
    description: string;
    version: string;
  };
  basePath: string;
  endpoints: ParsedEndpoint[];
  endpointsByTag: Map<string, ParsedEndpoint[]>;
  schemas: Map<string, ParsedSchema>;
  tags: string[];
}

// Swagger 2.0 has a single global basePath (/api/v1), but these routes are served at
// the host root. The spec lists them under their root path, so they skip the basePath.
export const ROOT_PATHS: readonly string[] = ['/health'];

// When an operation accepts several schemes (JWT or API key), the curl example shows the key.
const PREFERRED_SCHEME = 'ApiKeyAuth';

function resolveAuthHeader(
  security: string[],
  definitions: Record<string, SecurityDefinition> | undefined,
): string | null {
  const headerOf = (scheme: string): string | null => {
    const def = definitions?.[scheme];
    return def?.type === 'apiKey' && def.in === 'header' && def.name ? def.name : null;
  };
  const ordered = [...security].sort((a, b) => Number(b === PREFERRED_SCHEME) - Number(a === PREFERRED_SCHEME));
  for (const scheme of ordered) {
    const header = headerOf(scheme);
    if (header) return header;
  }
  return null;
}

// Helper to generate unique endpoint ID
function generateEndpointId(method: string, path: string): string {
  return `${method}-${path.replace(/[{}/]/g, '-').replace(/-+/g, '-').replace(/^-|-$/g, '')}`;
}

// Helper to resolve $ref to schema name
export function resolveRef(ref: string): string {
  return ref.replace('#/definitions/', '');
}

// Helper to get type string from schema
export function getTypeString(schema: SchemaRef | SchemaProperty | undefined): string {
  if (!schema) return 'unknown';

  if (schema.$ref) {
    return resolveRef(schema.$ref);
  }

  if (schema.type === 'array' && schema.items) {
    return `${getTypeString(schema.items)}[]`;
  }

  return schema.type || 'object';
}

// Parse Swagger 2.0 spec into easier-to-use format
export function parseOpenAPISpec(spec: SwaggerSpec): ParsedSpec {
  const endpoints: ParsedEndpoint[] = [];
  const endpointsByTag = new Map<string, ParsedEndpoint[]>();
  const schemas = new Map<string, ParsedSchema>();
  const tagsSet = new Set<string>();

  // Parse paths into endpoints
  for (const [path, pathItem] of Object.entries(spec.paths)) {
    const methods: Array<'get' | 'post' | 'put' | 'delete' | 'patch'> = ['get', 'post', 'put', 'delete', 'patch'];

    for (const method of methods) {
      const operation = pathItem[method];
      if (!operation) continue;

      // Extract body parameter as requestBody
      const bodyParam = operation.parameters?.find(p => p.in === 'body');
      const otherParams = operation.parameters?.filter(p => p.in !== 'body') || [];

      // Extract security requirements
      const security: string[] = [];
      if (operation.security) {
        for (const sec of operation.security) {
          security.push(...Object.keys(sec));
        }
      }

      // Parse responses
      const responses = Object.entries(operation.responses).map(([code, response]) => ({
        code,
        description: response.description,
        schema: response.schema,
      }));

      const endpoint: ParsedEndpoint = {
        id: generateEndpointId(method, path),
        path,
        fullPath: ROOT_PATHS.includes(path) ? path : `${spec.basePath}${path}`,
        method,
        summary: operation.summary,
        description: operation.description,
        tags: operation.tags || ['Other'],
        parameters: otherParams,
        requestBody: bodyParam?.schema ? {
          schema: bodyParam.schema,
          required: bodyParam.required || false,
        } : undefined,
        responses,
        security,
        authHeader: resolveAuthHeader(security, spec.securityDefinitions),
      };

      endpoints.push(endpoint);

      // Group by tags
      for (const tag of endpoint.tags) {
        tagsSet.add(tag);
        if (!endpointsByTag.has(tag)) {
          endpointsByTag.set(tag, []);
        }
        endpointsByTag.get(tag)!.push(endpoint);
      }
    }
  }

  // Parse definitions into schemas
  for (const [name, definition] of Object.entries(spec.definitions || {})) {
    const cleanName = name.replace('dto.', '');
    const properties: ParsedSchema['properties'] = [];
    const required = definition.required || [];

    for (const [propName, prop] of Object.entries(definition.properties || {})) {
      properties.push({
        name: propName,
        type: getTypeString(prop),
        description: prop.description,
        required: required.includes(propName),
        ref: prop.$ref ? resolveRef(prop.$ref) : undefined,
      });
    }

    schemas.set(cleanName, {
      name: cleanName,
      type: definition.type,
      properties,
      example: definition.example,
    });
  }

  // Sort tags for consistent ordering
  const tags = Array.from(tagsSet).sort();

  return {
    info: spec.info,
    basePath: spec.basePath,
    endpoints,
    endpointsByTag,
    schemas,
    tags,
  };
}

// Hook to load and parse OpenAPI spec
let cachedSpec: ParsedSpec | null = null;

export async function loadOpenAPISpec(): Promise<ParsedSpec> {
  if (cachedSpec) return cachedSpec;

  const response = await fetch('/docs/openapi.json');
  const spec: SwaggerSpec = await response.json();
  cachedSpec = parseOpenAPISpec(spec);
  return cachedSpec;
}
