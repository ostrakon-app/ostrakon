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
    if (type.endsWith('[]')) return 'text-purple-400';
    if (type === 'string') return 'text-emerald-400';
    if (type === 'number' || type === 'integer') return 'text-amber-400';
    if (type === 'boolean') return 'text-blue-400';
    if (type === 'object') return 'text-pink-400';
    return 'text-cyan-400'; // For referenced types
  };

  if (depth > 3) {
    return (
      <span className="text-text-muted text-sm italic">
        {t('schema.maxDepthReached')}
      </span>
    );
  }

  return (
    <div className={`${depth > 0 ? 'ml-4 pl-4 border-l border-border' : ''}`}>
      {schema.properties.length === 0 ? (
        <p className="text-text-muted text-sm italic">{t('schema.noProperties')}</p>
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
                    <span className="text-[10px] px-1 py-0.5 rounded bg-red-500/20 text-red-400">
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
                      onClick={() => toggleRef(prop.name)}
                      className="text-text-muted hover:text-text-secondary transition-colors"
                    >
                      {isExpanded
                        ? <ChevronUp className="w-4 h-4" />
                        : <ChevronDown className="w-4 h-4" />
                      }
                    </button>
                  )}
                </div>

                {/* Description */}
                {prop.description && (
                  <p className="text-text-muted text-xs mt-0.5 ml-4">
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
