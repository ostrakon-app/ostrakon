import { render, screen } from '@testing-library/react';
import React from 'react';
import { MarkdownRenderer } from '../MarkdownRenderer';

describe('MarkdownRenderer', () => {
  it('renders a note blockquote with a warning icon', () => {
    const { container } = render(<MarkdownRenderer content={'> Save the key now.'} />);

    const blockquote = container.querySelector('blockquote');
    expect(blockquote).not.toBeNull();
    expect(blockquote?.querySelector('svg')).not.toBeNull();
    expect(screen.getByText('Save the key now.')).toBeInTheDocument();
  });

  it('renders ordered lists with mono counters instead of native markers', () => {
    const { container } = render(<MarkdownRenderer content={'1. first\n2. second'} />);

    const items = container.querySelectorAll('ol > li');
    expect(items).toHaveLength(2);
    expect(items[0].className).toContain('flex');
    expect(items[0].className).toContain('gap-2.5');
    expect(items[0].children[0].textContent).toBe('01');
    expect(items[0].children[1].textContent).toBe('first');
    expect(screen.getByText('02')).toBeInTheDocument();
    expect(screen.getByText('second')).toBeInTheDocument();
  });
});
