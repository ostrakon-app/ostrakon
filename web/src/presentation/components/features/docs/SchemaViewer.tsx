import { ChevronDown, ChevronUp } from 'lucide-react';
import React, { useState } from 'react';
import { useTranslation } from 'react-i18next';
import type { ParsedSchema } from '@/shared/utils/openApiParser';

interface SchemaViewerProps {
  schema: ParsedSchema;
  schemas: Map<string, ParsedSchema>;
  depth?: number;
}

export const SchemaViewer: React.FC<SchemaViewerProps> = ({
  schema,
  schemas,
  depth = 0,
}) => {
  const [expandedRefs, setExpandedRefs] = useState<Set<string>>(new Set());
  const { t } = useTranslation('docs');

  const toggleRef = (ref: string) => {
    const newExpanded = new Set(expandedRefs);
    if (newExpanded.has(ref)) {
      newExpanded.delete(ref);
    } else {
      newExpanded.add(ref);
    }
    setExpandedRefs(newExpanded);
  };

  const getTypeColor = (type: string): string => {
    if (type.endsWith('[]')) return 'text-primary-text';
    if (type === 'string') return 'text-success';
    if (type === 'number' || type === 'integer') return 'text-warning';
    if (type === 'boolean') return 'text-info';
    if (type === 'object') return 'text-text-secondary';
    return 'text-primary-text'; // For referenced types
  };

  if (depth > 3) {
    return (
      <span className="text-text-secondary text-sm italic">
        {t('schema.maxDepthReached')}
      </span>
    );
  }

  return (
    <div className={`${depth > 0 ? 'ml-4 pl-4 border-l border-border' : ''}`}>
      {schema.properties.length === 0 ? (
        <p className="text-text-secondary text-sm italic">{t('schema.noProperties')}</p>
      ) : (
        <div className="space-y-2">
          {schema.properties.map((prop) => {
            const isRef = prop.ref && schemas.has(prop.ref.replace('dto.', ''));
            const refSchema = isRef ? schemas.get(prop.ref!.replace('dto.', '')) : null;
            const isExpanded = expandedRefs.has(prop.name);

            return (
              <div key={prop.name} className="text-sm">
                <div className="flex items-start gap-2">
                  {/* Property name */}
                  <span className="font-mono text-text-primary">
                    {prop.name}
                  </span>

                  {/* Required badge */}
                  {prop.required && (
                    <span className="rounded-sm border border-border bg-surface-elevated px-1 py-0.5 text-xs text-text-secondary">
                      {t('endpoint.required')}
                    </span>
                  )}

                  {/* Type */}
                  <span className={`font-mono ${getTypeColor(prop.type)}`}>
                    {prop.type}
                  </span>

                  {/* Expand button for refs */}
                  {refSchema && (
                    <button
                      type="button"
                      onClick={() => toggleRef(prop.name)}
                      aria-expanded={isExpanded}
                      aria-label={
                        isExpanded
                          ? t('schema.collapseProperty', { name: prop.name })
                          : t('schema.expandProperty', { name: prop.name })
                      }
                      className="text-text-secondary transition-colors hover:text-text-primary focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-primary"
                    >
                      {isExpanded
                        ? <ChevronUp className="size-4" />
                        : <ChevronDown className="size-4" />
                      }
                    </button>
                  )}
                </div>

                {/* Description */}
                {prop.description && (
                  <p className="text-text-secondary text-xs mt-0.5 ml-4">
                    {prop.description}
                  </p>
                )}

                {/* Expanded ref schema */}
                {isExpanded && refSchema && (
                  <div className="mt-2">
                    <SchemaViewer
                      schema={refSchema}
                      schemas={schemas}
                      depth={depth + 1}
                    />
                  </div>
                )}
              </div>
            );
          })}
        </div>
      )}
    </div>
  );
};
