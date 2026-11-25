import { render } from '@testing-library/react';
import React from 'react';
import { CodeBlock } from '../CodeBlock';

const colourOf = (container: HTMLElement, text: string): string | undefined => {
  const span = [...container.querySelectorAll('span')].find((s) => s.textContent === text);
  return span?.style.color;
};

describe('CodeBlock', () => {
  it('colours a curl command from the --os-code tokens', () => {
    const { container } = render(
      <CodeBlock code={'curl -X GET "https://x.test/api/v1/keys" \\\n  -H "X-API-Key: YOUR_API_KEY"'} language="bash" />,
    );

    expect(colourOf(container, 'curl')).toBe('var(--os-code-function)');
    expect(colourOf(container, '-X')).toBe('var(--os-code-flag)');
    expect(colourOf(container, '"https://x.test/api/v1/keys"')).toBe('var(--os-code-string)');
  });

  it('colours json keys and numbers from the --os-code tokens', () => {
    const { container } = render(<CodeBlock code={'{"count": 3}'} language="json" />);

    expect(colourOf(container, '"count"')).toBe('var(--os-code-property)');
    expect(colourOf(container, '3')).toBe('var(--os-code-number)');
  });

  it('never paints a hex colour', () => {
    const { container } = render(<CodeBlock code={'const a = "b";'} language="typescript" />);

    for (const span of container.querySelectorAll<HTMLElement>('span')) {
      expect(span.style.color).not.toMatch(/#|rgb/);
    }
  });
});
