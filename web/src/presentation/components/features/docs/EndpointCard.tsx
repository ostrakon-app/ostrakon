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

const methodColors: Record<string, { bg: string; text: string }> = {
  get: { bg: 'bg-success/20', text: 'text-success' },
  post: { bg: 'bg-info/20', text: 'text-info' },
  put: { bg: 'bg-warning/20', text: 'text-warning' },
  delete: { bg: 'bg-error/20', text: 'text-error' },
  patch: { bg: 'bg-purple-500/20', text: 'text-purple-400' },
};

export const EndpointCard: React.FC<EndpointCardProps> = ({
  endpoint,
  schemas,
  basePath,
}) => {
  const { t } = useTranslation('docs');
  const [isExpanded, setIsExpanded] = useState(false);
  const colors = methodColors[endpoint.method] || methodColors.get;

  // Generate curl example
  const generateCurlExample = (): string => {
    let curl = `curl -X ${endpoint.method.toUpperCase()} "${basePath}${endpoint.path}"`;

    if (endpoint.security.length > 0) {
      if (endpoint.security.includes('BearerAuth')) {
        curl += ` \\\n  -H "Authorization: Bearer YOUR_TOKEN"`;
      }
      if (endpoint.security.includes('ApiKeyAuth')) {
        curl += ` \\\n  -H "X-API-Key: YOUR_API_KEY"`;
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
    <div className="rounded-lg border border-border bg-surface overflow-hidden">
      {/* Header - always visible */}
      <button
        onClick={() => setIsExpanded(!isExpanded)}
        className="w-full flex items-center gap-3 p-4 text-left hover:bg-surface-hover transition-colors"
      >
        {/* Method badge */}
        <span className={`px-2 py-1 rounded text-xs font-bold uppercase ${colors.bg} ${colors.text}`}>
          {endpoint.method}
        </span>

        {/* Path */}
        <span className="font-mono text-sm text-text-primary flex-1">
          {endpoint.path}
        </span>

        {/* Security badges */}
        {endpoint.security.length > 0 && (
          <div className="flex items-center gap-1">
            {endpoint.security.includes('BearerAuth') && (
              <span className="text-xs px-1.5 py-0.5 rounded bg-warning/20 text-warning">
                {t('endpoint.bearer')}
              </span>
            )}
            {endpoint.security.includes('ApiKeyAuth') && (
              <span className="text-xs px-1.5 py-0.5 rounded bg-purple-500/20 text-purple-400">
                {t('endpoint.apiKey')}
              </span>
            )}
          </div>
        )}

        {/* Expand icon */}
        {isExpanded
          ? <ChevronUp className="w-4 h-4 text-text-muted" />
          : <ChevronDown className="w-4 h-4 text-text-muted" />
        }
      </button>

      {/* Summary */}
      <div className="px-4 pb-3 -mt-1">
        <p className="text-sm text-text-secondary">{endpoint.summary}</p>
      </div>

      {/* Expanded content */}
      {isExpanded && (
        <div className="border-t border-border p-4 space-y-6">
          {/* Description */}
          {endpoint.description && endpoint.description !== endpoint.summary && (
            <div>
              <h4 className="text-sm font-medium text-text-primary mb-2">{t('endpoint.description')}</h4>
              <p className="text-sm text-text-secondary">{endpoint.description}</p>
            </div>
          )}

          {/* Parameters */}
          {endpoint.parameters.length > 0 && (
            <div>
              <h4 className="text-sm font-medium text-text-primary mb-2">{t('endpoint.parameters')}</h4>
              <div className="space-y-2">
                {endpoint.parameters.map((param) => (
                  <div
                    key={param.name}
                    className="flex items-start gap-2 text-sm"
                  >
                    <span className="font-mono text-text-primary">{param.name}</span>
                    <span className="text-xs px-1 py-0.5 rounded bg-surface-hover text-text-secondary">
                      {param.in}
                    </span>
                    <span className="text-text-muted">
                      {param.type || getTypeString(param.schema)}
                    </span>
                    {param.required && (
                      <span className="text-xs px-1 py-0.5 rounded bg-error/20 text-error">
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

          {/* Request Body */}
          {requestSchema && (
            <div>
              <h4 className="text-sm font-medium text-text-primary mb-2">
                {t('endpoint.requestBody')}
                {endpoint.requestBody?.required && (
                  <span className="ml-2 text-xs px-1 py-0.5 rounded bg-error/20 text-error">
                    {t('endpoint.required')}
                  </span>
                )}
              </h4>
              <div className="p-3 rounded bg-background border border-border">
                <SchemaViewer schema={requestSchema} schemas={schemas} />
              </div>
            </div>
          )}

          {/* Response */}
          {successResponse && (
            <div>
              <h4 className="text-sm font-medium text-text-primary mb-2">
                {t('endpoint.response')}
                <span className="ml-2 text-xs px-1.5 py-0.5 rounded bg-success/20 text-success">
                  {successResponse.code}
                </span>
              </h4>
              <div className="p-3 rounded bg-background border border-border">
                <SchemaViewer schema={successResponse.schema} schemas={schemas} />
              </div>
            </div>
          )}

          {/* cURL Example */}
          <div>
            <h4 className="text-sm font-medium text-text-primary mb-2">{t('endpoint.example')}</h4>
            <CodeBlock code={generateCurlExample()} language="bash" />
          </div>

          {/* All Responses */}
          <div>
            <h4 className="text-sm font-medium text-text-primary mb-2">{t('endpoint.responseCodes')}</h4>
            <div className="space-y-1">
              {endpoint.responses.map((response) => (
                <div key={response.code} className="flex items-center gap-2 text-sm">
                  <span
                    className={`px-1.5 py-0.5 rounded text-xs font-mono ${
                      response.code.startsWith('2')
                        ? 'bg-success/20 text-success'
                        : response.code.startsWith('4')
                        ? 'bg-warning/20 text-warning'
                        : 'bg-error/20 text-error'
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
