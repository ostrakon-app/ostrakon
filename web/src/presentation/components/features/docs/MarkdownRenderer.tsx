import { AlertTriangle } from 'lucide-react';
import React from 'react';
import ReactMarkdown from 'react-markdown';
import { Link } from 'react-router-dom';
import remarkGfm from 'remark-gfm';
import { CodeBlock } from './CodeBlock';

// App routes such as `/docs/api/Events`. A plain <a> would leave the HashRouter
// and load the real path instead of the `#/docs/...` route.
const isInternalHref = (href?: string): boolean =>
  !!href && href.startsWith('/') && !href.startsWith('//');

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
          <h2 className="mb-1.5 mt-4 text-lg font-semibold text-text-primary">
            {children}
          </h2>
        ),
        h3: ({ children }) => (
          <h3 className="mb-1.5 mt-4 text-base font-semibold text-text-primary">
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
        ol: ({ children }) => {
          const items = React.Children.toArray(children).filter((child) => React.isValidElement(child));
          return (
            <ol className="mb-3 flex flex-col gap-1.5 text-sm text-text-secondary">
              {items.map((child, index) => {
                const item = child as React.ReactElement<{ children?: React.ReactNode; className?: string }>;
                return React.cloneElement(item, {
                  className: 'flex gap-2.5',
                  children: (
                    <>
                      <span className="font-mono text-primary-text">
                        {String(index + 1).padStart(2, '0')}
                      </span>
                      <div className="min-w-0 flex-1">{item.props.children}</div>
                    </>
                  ),
                });
              })}
            </ol>
          );
        },
        li: ({ children, className }) => (
          <li className={className}>
            {children}
          </li>
        ),

        // Links
        a: ({ href, children }) =>
          isInternalHref(href) ? (
            <Link to={href as string} className="text-primary-text hover:underline">
              {children}
            </Link>
          ) : (
            <a
              href={href}
              className="text-primary-text hover:underline"
              target={href?.startsWith('http') ? '_blank' : undefined}
              rel={href?.startsWith('http') ? 'noopener noreferrer' : undefined}
            >
              {children}
            </a>
          ),

        // Inline code only. react-markdown v10 has no `inline` flag and a bare fence
        // (no language) reaches here without a language- class, so fenced blocks are
        // handled by `pre` below.
        code: ({ children, ...props }) => (
          <code
            className="rounded bg-surface-hover px-1.5 py-0.5 font-mono text-xs text-primary-text"
            {...props}
          >
            {children}
          </code>
        ),

        // Fenced blocks, with or without a language
        pre: ({ children }) => {
          const codeEl = React.Children.toArray(children).find(
            (child): child is React.ReactElement<{ className?: string; children?: React.ReactNode }> =>
              React.isValidElement(child),
          );
          const language = /language-(\S+)/.exec(codeEl?.props.className ?? '')?.[1];
          return (
            <div className="mb-3">
              <CodeBlock
                code={String(codeEl?.props.children ?? '')}
                language={language ?? 'text'}
                variant="plain"
              />
            </div>
          );
        },

        blockquote: ({ children }) => (
          <blockquote className="mb-3 flex items-start gap-2.5 rounded-lg border border-warning px-3 py-2.5 text-warning">
            <AlertTriangle className="mt-0.5 size-4 shrink-0" />
            <span className="flex-1 [&_p]:mb-0 [&_p]:text-warning">{children}</span>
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
          <thead>
            {children}
          </thead>
        ),
        tbody: ({ children }) => (
          <tbody className="divide-y divide-border">
            {children}
          </tbody>
        ),
        tr: ({ children }) => (
          <tr>
            {children}
          </tr>
        ),
        th: ({ children }) => (
          <th className="px-3 py-2 text-left text-xs font-semibold uppercase tracking-widest text-text-secondary">
            {children}
          </th>
        ),
        td: ({ children }) => (
          <td className="px-3 py-2 text-xs text-text-secondary">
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
