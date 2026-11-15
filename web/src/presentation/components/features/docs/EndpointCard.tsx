import { ChevronDown, ChevronUp } from 'lucide-react';
import React, { useState } from 'react';
import { useTranslation } from 'react-i18next';
import type { ParsedEndpoint, ParsedSchema } from '@/shared/utils/openApiParser';
import { resolveRef, getTypeString } from '@/shared/utils/openApiParser';
import { CodeBlock } from './CodeBlock';
import { SchemaViewer } from './SchemaViewer';

interface EndpointCardProps {
  endpoint: ParsedEndpoint;
  schemas: Map<string, ParsedSchema>;
  basePath: string;
}

const methodColors: Record<string, string> = {
  get: 'text-success',
  post: 'text-primary',
  put: 'text-warning',
  patch: 'text-warning',
  delete: 'text-error',
};

export const EndpointCard: React.FC<EndpointCardProps> = ({
  endpoint,
  schemas,
  basePath,
}) => {
  const { t } = useTranslation('docs');
  const [isExpanded, setIsExpanded] = useState(false);
  const methodColor = methodColors[endpoint.method] || methodColors.get;

  const authLabel = endpoint.security.includes('BearerAuth')
    ? t('endpoint.auth.jwt')
    : endpoint.security.includes('ApiKeyAuth')
      ? t('endpoint.auth.key')
      : t('endpoint.auth.none');

  // Generate curl example
  const generateCurlExample = (): string => {
    let curl = `curl -X ${endpoint.method.toUpperCase()} "${basePath}${endpoint.path}"`;

    if (endpoint.security.length > 0) {
      if (endpoint.security.includes('BearerAuth')) {
        curl += ` \\\n  -H "Authorization: Bearer $TOKEN"`;
      }
      if (endpoint.security.includes('ApiKeyAuth')) {
        curl += ` \\\n  -H "X-API-Key: $BC_KEY"`;
      }
    }

    if (endpoint.requestBody) {
      curl += ` \\\n  -H "Content-Type: application/json"`;
      curl += ` \\\n  -d '{}'`;
    }

    return curl;
  };

  // Get request body schema
  const getRequestSchema = (): ParsedSchema | null => {
    if (!endpoint.requestBody?.schema?.$ref) return null;
    const schemaName = resolveRef(endpoint.requestBody.schema.$ref).replace('dto.', '');
    return schemas.get(schemaName) || null;
  };

  // Get success response schema
  const getSuccessResponseSchema = (): { code: string; schema: ParsedSchema } | null => {
    const successResponse = endpoint.responses.find(r => r.code === '200' || r.code === '201');
    if (!successResponse?.schema?.$ref) return null;
    const schemaName = resolveRef(successResponse.schema.$ref).replace('dto.', '');
    const schema = schemas.get(schemaName);
    return schema ? { code: successResponse.code, schema } : null;
  };

  const requestSchema = getRequestSchema();
  const successResponse = getSuccessResponseSchema();

  return (
    <div className="overflow-hidden rounded-md border border-border bg-surface">
      <button
        type="button"
        onClick={() => setIsExpanded(!isExpanded)}
        aria-expanded={isExpanded}
        className="flex w-full flex-wrap items-center gap-3 px-3 py-2.5 text-left transition-colors hover:bg-surface-hover focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-primary"
      >
        <span className={`w-14 shrink-0 font-mono text-xs font-semibold uppercase ${methodColor}`}>
          {endpoint.method}
        </span>
        <span className="break-all font-mono text-xs text-text-primary">{endpoint.path}</span>
        <span className="min-w-[140px] flex-1 text-sm text-text-secondary">{endpoint.summary}</span>
        <span className="rounded-full border border-border px-2 py-0 text-xs text-text-secondary">
          {authLabel}
        </span>
        {isExpanded ? (
          <ChevronUp className="size-4 shrink-0 text-text-muted" />
        ) : (
          <ChevronDown className="size-4 shrink-0 text-text-muted" />
        )}
      </button>

      {isExpanded && (
        <div className="flex flex-col gap-5 border-t border-border bg-background p-4">
          {endpoint.description && endpoint.description !== endpoint.summary && (
            <div>
              <h4 className="mb-1.5 text-sm font-medium text-text-primary">{t('endpoint.description')}</h4>
              <p className="text-sm text-text-secondary">{endpoint.description}</p>
            </div>
          )}

          {endpoint.parameters.length > 0 && (
            <div>
              <h4 className="mb-1.5 text-sm font-medium text-text-primary">{t('endpoint.parameters')}</h4>
              <div className="flex flex-col gap-1.5">
                {endpoint.parameters.map((param) => (
                  <div key={param.name} className="flex flex-wrap items-center gap-2 text-sm">
                    <span className="font-mono text-text-primary">{param.name}</span>
                    <span className="rounded bg-surface-hover px-1 py-0.5 text-xs text-text-secondary">
                      {param.in}
                    </span>
                    <span className="text-text-muted">
                      {param.type || getTypeString(param.schema)}
                    </span>
                    {param.required && (
                      <span className="rounded bg-error/15 px-1 py-0.5 text-xs text-error">
                        {t('endpoint.required')}
                      </span>
                    )}
                    {param.description && (
                      <span className="text-text-muted">— {param.description}</span>
                    )}
                  </div>
                ))}
              </div>
            </div>
          )}

          {requestSchema && (
            <div>
              <h4 className="mb-1.5 flex items-center gap-2 text-sm font-medium text-text-primary">
                {t('endpoint.requestBody')}
                {endpoint.requestBody?.required && (
                  <span className="rounded bg-error/15 px-1 py-0.5 text-xs text-error">
                    {t('endpoint.required')}
                  </span>
                )}
              </h4>
              <div className="rounded-md border border-border bg-surface p-3">
                <SchemaViewer schema={requestSchema} schemas={schemas} />
              </div>
            </div>
          )}

          {successResponse && (
            <div>
              <h4 className="mb-1.5 flex items-center gap-2 text-sm font-medium text-text-primary">
                {t('endpoint.response')}
                <span className="rounded bg-success/15 px-1.5 py-0.5 text-xs text-success">
                  {successResponse.code}
                </span>
              </h4>
              <div className="rounded-md border border-border bg-surface p-3">
                <SchemaViewer schema={successResponse.schema} schemas={schemas} />
              </div>
            </div>
          )}

          <div>
            <h4 className="mb-1.5 text-sm font-medium text-text-primary">{t('endpoint.example')}</h4>
            <CodeBlock code={generateCurlExample()} language="bash" />
          </div>

          <div>
            <h4 className="mb-1.5 text-sm font-medium text-text-primary">{t('endpoint.responseCodes')}</h4>
            <div className="flex flex-col gap-1">
              {endpoint.responses.map((response) => (
                <div key={response.code} className="flex items-center gap-2 text-sm">
                  <span
                    className={`rounded px-1.5 py-0.5 font-mono text-xs ${
                      response.code.startsWith('2')
                        ? 'bg-success/15 text-success'
                        : response.code.startsWith('4')
                          ? 'bg-warning/15 text-warning'
                          : 'bg-error/15 text-error'
                    }`}
                  >
                    {response.code}
                  </span>
                  <span className="text-text-secondary">{response.description}</span>
                </div>
              ))}
            </div>
          </div>
        </div>
      )}
    </div>
  );
};
