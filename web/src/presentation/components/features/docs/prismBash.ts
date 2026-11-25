import { Prism } from 'prism-react-renderer';

// prism-react-renderer ships no shell grammar, so curl examples were never coloured.
// Minimal one: command name, flags, strings, $variables, comments.
const variable = /\$\w+|\$\{[^}]+\}/;

Prism.languages.bash = {
  comment: { pattern: /(^|[^"{\\$])#.*/, lookbehind: true },
  string: {
    pattern: /"(?:\\[\s\S]|[^"\\])*"|'[^']*'/,
    greedy: true,
    inside: { variable },
  },
  variable,
  parameter: { pattern: /(^|\s)-{1,2}[A-Za-z][\w-]*/, lookbehind: true },
  function: { pattern: /^[A-Za-z][\w.-]*/m },
  operator: /\\$|&&|\|\||[|;]/m,
};
