import { Copy, Check } from 'lucide-react';
import { Highlight, themes } from 'prism-react-renderer';
import React, { useEffect, useRef, useState } from 'react';
import { useTranslation } from 'react-i18next';
import { useThemeStore } from '@/presentation/stores/themeStore';

interface CodeBlockProps {
  code: string;
  language?: string;
  title?: string;
  showCopy?: boolean;
  showLineNumbers?: boolean;
  variant?: 'default' | 'plain';
  bordered?: boolean;
}

export const CodeBlock: React.FC<CodeBlockProps> = ({
  code,
  language = 'typescript',
  title,
  showCopy = true,
  showLineNumbers = false,
  variant = 'default',
  bordered = true,
}) => {
  const [copied, setCopied] = useState(false);
  const { t } = useTranslation('docs');
  const themeId = useThemeStore((state) => state.themeId);
  const prismTheme = themeId === 'light' ? themes.github : themes.nightOwl;
  const resetTimer = useRef<number | null>(null);

  useEffect(() => () => {
    if (resetTimer.current !== null) {
      window.clearTimeout(resetTimer.current);
    }
  }, []);

  const handleCopy = async () => {
    try {
      await navigator.clipboard.writeText(code);
      setCopied(true);
      if (resetTimer.current !== null) {
        window.clearTimeout(resetTimer.current);
      }
      resetTimer.current = window.setTimeout(() => setCopied(false), 2000);
    } catch {
      // Clipboard can be unavailable (insecure context) or denied by the user.
    }
  };

  // Map common language aliases
  const languageMap: Record<string, string> = {
    'js': 'javascript',
    'ts': 'typescript',
    'sh': 'bash',
    'shell': 'bash',
    'curl': 'bash',
  };

  const normalizedLanguage = languageMap[language] || language;
  const isPlain = variant === 'plain';

  return (
    <div className={`relative overflow-hidden bg-surface ${bordered ? 'rounded-md border border-border' : ''}`}>
      {!isPlain && (title || showCopy) && (
        <div className="flex items-center justify-between border-b border-border bg-surface-hover px-4 py-2">
          <span className="truncate font-mono text-xs text-text-secondary">
            {title ?? normalizedLanguage}
          </span>
          {showCopy && (
            <button
              onClick={handleCopy}
              aria-label={copied ? t('code.copied') : t('code.copyAria')}
              className="ml-4 flex items-center gap-1.5 text-xs text-text-secondary transition-colors hover:text-text-primary focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-primary"
            >
              {copied
                ? <Check className="size-4" />
                : <Copy className="size-4" />
              }
              <span className={copied ? 'text-success' : ''}>
                {copied ? t('code.copied') : t('code.copy')}
              </span>
            </button>
          )}
        </div>
      )}
      <Highlight
        theme={prismTheme}
        code={code.trim()}
        language={normalizedLanguage}
      >
        {({ className, style, tokens, getLineProps, getTokenProps }) => (
          <pre
            className={`${className} overflow-x-auto font-mono ${isPlain ? 'px-3.5 py-3 pr-10 text-xs' : 'p-4 text-sm'}`}
            style={{ ...style, background: 'transparent', margin: 0 }}
          >
            {tokens.map((line, i) => (
              <div key={i} {...getLineProps({ line })} className="table-row">
                {showLineNumbers && (
                  <span className="table-cell pr-4 text-text-secondary select-none text-right">
                    {i + 1}
                  </span>
                )}
                <span className="table-cell">
                  {line.map((token, key) => (
                    <span key={key} {...getTokenProps({ token })} />
                  ))}
                </span>
              </div>
            ))}
          </pre>
        )}
      </Highlight>
      {/* Deliberate deviation from the design: fenced docs blocks keep a copy
          action. Copying the snippet is the main task on an API docs page. */}
      {isPlain && showCopy && (
        <button
          onClick={handleCopy}
          aria-label={copied ? t('code.copied') : t('code.copyAria')}
          title={copied ? t('code.copied') : t('code.copy')}
          className="absolute right-2 top-2 grid size-7 place-items-center rounded-sm border border-border bg-surface-elevated text-text-secondary transition-colors hover:text-text-primary focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-primary"
        >
          {copied
            ? <Check className="size-3.5 text-success" />
            : <Copy className="size-3.5" />
          }
        </button>
      )}
    </div>
  );
};
