import React from 'react';
import ReactMarkdown from 'react-markdown';
import remarkGfm from 'remark-gfm';
import { CodeBlock } from './CodeBlock';

interface MarkdownRendererProps {
  content: string;
}

export const MarkdownRenderer: React.FC<MarkdownRendererProps> = ({ content }) => {
  return (
    <ReactMarkdown
      remarkPlugins={[remarkGfm]}
      components={{
        // Headings
        h1: ({ children }) => (
          <h1 className="mb-3 mt-0 text-2xl font-bold tracking-tight text-text-primary">
            {children}
          </h1>
        ),
        h2: ({ children }) => (
          <h2 className="mb-2 mt-6 text-base font-semibold text-text-primary">
            {children}
          </h2>
        ),
        h3: ({ children }) => (
          <h3 className="mb-1.5 mt-4 text-sm font-semibold text-text-primary">
            {children}
          </h3>
        ),
        h4: ({ children }) => (
          <h4 className="mb-1 mt-3 text-sm font-medium text-text-primary">
            {children}
          </h4>
        ),

        // Paragraphs
        p: ({ children }) => (
          <p className="mb-3 text-sm leading-relaxed text-text-secondary">
            {children}
          </p>
        ),

        // Lists
        ul: ({ children }) => (
          <ul className="mb-3 ml-5 list-disc space-y-1 text-sm text-text-secondary">
            {children}
          </ul>
        ),
        ol: ({ children }) => (
          <ol className="mb-3 ml-5 list-decimal space-y-1 text-sm text-text-secondary">
            {children}
          </ol>
        ),
        li: ({ children }) => (
          <li className="pl-1">
            {children}
          </li>
        ),

        // Links
        a: ({ href, children }) => (
          <a
            href={href}
            className="text-primary hover:underline"
            target={href?.startsWith('http') ? '_blank' : undefined}
            rel={href?.startsWith('http') ? 'noopener noreferrer' : undefined}
          >
            {children}
          </a>
        ),

        // Code
        code: ({ className, children, ...props }) => {
          const match = /language-(\w+)/.exec(className || '');
          const isInline = !match;

          if (isInline) {
            return (
              <code
                className="rounded bg-surface-hover px-1.5 py-0.5 font-mono text-xs text-primary"
                {...props}
              >
                {children}
              </code>
            );
          }

          return (
            <CodeBlock
              code={String(children)}
              language={match[1]}
            />
          );
        },

        // Block elements
        pre: ({ children }) => (
          <div className="mb-3">
            {children}
          </div>
        ),

        blockquote: ({ children }) => (
          <blockquote className="mb-3 rounded-md border border-warning/40 bg-warning/5 px-3 py-2 [&_p]:mb-0 [&_p]:text-warning">
            {children}
          </blockquote>
        ),

        // Tables
        table: ({ children }) => (
          <div className="mb-3 overflow-x-auto rounded-md border border-border">
            <table className="w-full border-collapse">
              {children}
            </table>
          </div>
        ),
        thead: ({ children }) => (
          <thead className="bg-surface-hover">
            {children}
          </thead>
        ),
        tbody: ({ children }) => (
          <tbody className="divide-y divide-border">
            {children}
          </tbody>
        ),
        tr: ({ children }) => (
          <tr className="transition-colors hover:bg-surface-hover">
            {children}
          </tr>
        ),
        th: ({ children }) => (
          <th className="px-3 py-2 text-left text-xs font-semibold uppercase tracking-widest text-text-muted">
            {children}
          </th>
        ),
        td: ({ children }) => (
          <td className="px-3 py-2 text-sm text-text-secondary">
            {children}
          </td>
        ),

        // Horizontal rule
        hr: () => (
          <hr className="my-6 border-border" />
        ),

        // Strong and emphasis
        strong: ({ children }) => (
          <strong className="font-semibold text-text-primary">
            {children}
          </strong>
        ),
        em: ({ children }) => (
          <em className="italic">
            {children}
          </em>
        ),

        // Images
        img: ({ src, alt }) => (
          <img
            src={src}
            alt={alt}
            className="my-3 h-auto max-w-full rounded-md"
            loading="lazy"
          />
        ),
      }}
    >
      {content}
    </ReactMarkdown>
  );
};
