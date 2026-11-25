import apiOverviewMarkdown from '@docs/api.md?raw';
import React from 'react';
import { MarkdownRenderer } from '@/presentation/components/features/docs';

// The API overview is bundled from docs/api.md; the user guides live on the docs site.
export const DocPage: React.FC = () => (
  <div className="flex flex-col gap-3.5">
    <article className="min-w-0">
      <MarkdownRenderer content={apiOverviewMarkdown} />
    </article>
  </div>
);
