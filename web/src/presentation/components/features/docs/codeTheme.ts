import type { PrismTheme } from 'prism-react-renderer';

// Syntax colours come from the --os-* tokens, so dark and light follow the page theme
// without any per-theme branch. Comments and punctuation reuse text-secondary; plain
// text is text-primary. Every pair is checked at 4.5:1 on --os-background by
// contrast.test.ts.
export const osCodeTheme: PrismTheme = {
  plain: { color: 'var(--os-text-primary)', backgroundColor: 'transparent' },
  styles: [
    { types: ['comment', 'prolog', 'doctype', 'cdata'], style: { color: 'var(--os-text-secondary)', fontStyle: 'italic' } },
    { types: ['punctuation', 'operator'], style: { color: 'var(--os-text-secondary)' } },
    { types: ['keyword', 'atrule', 'selector', 'important'], style: { color: 'var(--os-code-keyword)' } },
    { types: ['string', 'char', 'attr-value', 'regex', 'url', 'inserted'], style: { color: 'var(--os-code-string)' } },
    { types: ['function', 'class-name', 'builtin'], style: { color: 'var(--os-code-function)' } },
    { types: ['number', 'boolean', 'constant', 'symbol'], style: { color: 'var(--os-code-number)' } },
    { types: ['property', 'tag', 'entity'], style: { color: 'var(--os-code-property)' } },
    { types: ['parameter', 'attr-name'], style: { color: 'var(--os-code-flag)' } },
    { types: ['variable'], style: { color: 'var(--os-code-variable)' } },
    { types: ['deleted'], style: { color: 'var(--os-error)' } },
  ],
};
