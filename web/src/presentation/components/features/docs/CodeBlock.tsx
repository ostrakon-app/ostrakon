import { Copy, Check } from 'lucide-react';
import { Highlight, themes } from 'prism-react-renderer';
import React, { useState } from 'react';
import { useThemeStore } from '@/presentation/stores/themeStore';

interface CodeBlockProps {
  code: string;
  language?: string;
  title?: string;
  showCopy?: boolean;
  showLineNumbers?: boolean;
}

export const CodeBlock: React.FC<CodeBlockProps> = ({
  code,
  language = 'typescript',
  title,
  showCopy = true,
  showLineNumbers = false,
}) => {
  const [copied, setCopied] = useState(false);
  const themeId = useThemeStore((state) => state.themeId);
  const prismTheme = themeId === 'light' ? themes.github : themes.nightOwl;

  const handleCopy = async () => {
    await navigator.clipboard.writeText(code);
    setCopied(true);
    setTimeout(() => setCopied(false), 2000);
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

  return (
    <div className="bg-surface border border-border rounded-xl overflow-hidden">
      {(title || showCopy) && (
        <div className="flex items-center justify-between px-4 py-2 border-b border-border bg-surface-hover">
          <span className="text-xs font-mono text-text-muted truncate">
            {title ?? normalizedLanguage}
          </span>
          {showCopy && (
            <button
              onClick={handleCopy}
              aria-label={copied ? 'Copied' : 'Copy code'}
              className="flex items-center gap-1.5 text-xs text-text-secondary hover:text-text-primary transition-colors ml-4"
            >
              {copied
                ? <Check className="w-4 h-4" />
                : <Copy className="w-4 h-4" />
              }
              <span className={copied ? 'text-success' : ''}>{copied ? 'Copied' : 'Copy'}</span>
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
            className={`${className} p-4 overflow-x-auto text-sm`}
            style={{ ...style, background: 'transparent', margin: 0 }}
          >
            {tokens.map((line, i) => (
              <div key={i} {...getLineProps({ line })} className="table-row">
                {showLineNumbers && (
                  <span className="table-cell pr-4 text-text-muted select-none text-right">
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
    </div>
  );
};
