import { fireEvent, render, screen } from '@testing-library/react';
import React from 'react';
import { MemoryRouter, Route, Routes, useLocation } from 'react-router-dom';
import { MarkdownRenderer } from '../MarkdownRenderer';

const Location: React.FC = () => <div data-testid="loc">{useLocation().pathname}</div>;

const renderInRouter = (content: string) =>
  render(
    <MemoryRouter initialEntries={['/docs/guides/getting-started']}>
      <Routes>
        <Route
          path="*"
          element={
            <>
              <MarkdownRenderer content={content} />
              <Location />
            </>
          }
        />
      </Routes>
    </MemoryRouter>
  );

describe('MarkdownRenderer', () => {
  it('renders a note blockquote with a warning icon', () => {
    const { container } = renderInRouter('> Save the key now.');

    const blockquote = container.querySelector('blockquote');
    expect(blockquote).not.toBeNull();
    expect(blockquote?.querySelector('svg')).not.toBeNull();
    expect(screen.getByText('Save the key now.')).toBeInTheDocument();
  });

  it('renders ordered lists with mono counters instead of native markers', () => {
    const { container } = renderInRouter('1. first\n2. second');

    const items = container.querySelectorAll('ol > li');
    expect(items).toHaveLength(2);
    expect(items[0].className).toContain('flex');
    expect(items[0].className).toContain('gap-2.5');
    expect(items[0].children[0].textContent).toBe('01');
    expect(items[0].children[1].textContent).toBe('first');
    expect(screen.getByText('02')).toBeInTheDocument();
    expect(screen.getByText('second')).toBeInTheDocument();
  });

  describe('links (BEC-287)', () => {
    it('routes an internal link through the router instead of a page load', () => {
      renderInRouter('See [Events](/docs/guides/events).');

      const link = screen.getByRole('link', { name: 'Events' });
      // The router resolves the href for the HashRouter; a raw <a href="/docs/...">
      // would navigate to the real path and leave the SPA.
      expect(link).not.toHaveAttribute('target');
      const notPrevented = fireEvent.click(link);

      expect(notPrevented).toBe(false);
      expect(screen.getByTestId('loc')).toHaveTextContent('/docs/guides/events');
    });

    it('keeps external links opening in a new tab', () => {
      renderInRouter('[Site](https://ostrakon.dev)');

      const link = screen.getByRole('link', { name: 'Site' });
      expect(link).toHaveAttribute('href', 'https://ostrakon.dev');
      expect(link).toHaveAttribute('target', '_blank');
      expect(link).toHaveAttribute('rel', 'noopener noreferrer');
    });

    it('leaves anchors, mailto and relative links as plain anchors', () => {
      renderInRouter('[a](#top) [m](mailto:x@y.z) [r](./features/build-info.md) [p](//cdn.example/x)');

      for (const [name, href] of [
        ['a', '#top'],
        ['m', 'mailto:x@y.z'],
        ['r', './features/build-info.md'],
        ['p', '//cdn.example/x'],
      ]) {
        const link = screen.getByRole('link', { name });
        expect(link).toHaveAttribute('href', href);
        expect(link).not.toHaveAttribute('target');
      }
    });
  });

  describe('code (BEC-292)', () => {
    const diagram = '┌───┐\n│ A │\n└───┘';

    it('renders a fence without a language as a block that keeps its lines', () => {
      const { container } = renderInRouter('```\n' + diagram + '\n```');

      const pre = container.querySelector('pre');
      expect(pre).not.toBeNull();
      expect(pre?.className).toContain('overflow-x-auto');
      expect(pre?.className).toContain('font-mono');
      expect(pre?.textContent).toBe(diagram.replace(/\n/g, ''));
      expect(pre?.querySelectorAll('.table-row')).toHaveLength(3);
    });

    it('renders a fence with a language as a block', () => {
      const { container } = renderInRouter('```bash\necho hi\n```');

      expect(container.querySelector('pre')).not.toBeNull();
      expect(container.querySelector('pre')?.textContent).toBe('echo hi');
    });

    it('keeps inline code inline', () => {
      const { container } = renderInRouter('Use `/auth/rotate` now.');

      expect(container.querySelector('pre')).toBeNull();
      const code = container.querySelector('p > code');
      expect(code).not.toBeNull();
      expect(code?.textContent).toBe('/auth/rotate');
    });
  });
});
