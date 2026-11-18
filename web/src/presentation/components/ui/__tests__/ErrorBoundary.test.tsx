import { fireEvent, render, screen } from '@testing-library/react';
import React from 'react';
import { MemoryRouter } from 'react-router-dom';
import '@/shared/i18n';
import { ErrorBoundary } from '../ErrorBoundary';

const Bomb: React.FC<{ armed?: boolean }> = ({ armed = true }) => {
  if (armed) throw new Error('render exploded');
  return <div>{'recovered content'}</div>;
};

const boundary = (armed: boolean, key?: string) => (
  <MemoryRouter>
    <ErrorBoundary key={key}>
      <Bomb armed={armed} />
    </ErrorBoundary>
  </MemoryRouter>
);

describe('ErrorBoundary', () => {
  beforeEach(() => {
    // React logs every caught error in development; silence it.
    vi.spyOn(console, 'error').mockImplementation(() => {});
  });

  afterEach(() => {
    vi.restoreAllMocks();
  });

  it('renders the fallback and keeps its siblings mounted', () => {
    render(
      <MemoryRouter>
        <nav aria-label="sidebar">{'sidebar'}</nav>
        <ErrorBoundary>
          <Bomb />
        </ErrorBoundary>
      </MemoryRouter>,
    );

    expect(screen.getByRole('alert')).toHaveTextContent('Something went wrong');
    expect(screen.getByRole('navigation', { name: 'sidebar' })).toBeInTheDocument();
  });

  it('logs the error and never renders it', () => {
    render(boundary(true));

    expect(console.error).toHaveBeenCalledWith(
      '[ErrorBoundary]',
      expect.any(Error),
      expect.anything(),
    );
    expect(screen.queryByText(/render exploded/)).not.toBeInTheDocument();
    expect(screen.queryByText(/at Bomb/)).not.toBeInTheDocument();
  });

  it('offers a link back to the dashboard', () => {
    render(boundary(true));

    expect(screen.getByRole('link', { name: 'Go to dashboard' })).toHaveAttribute(
      'href',
      '/dashboard',
    );
  });

  it('retries by resetting the boundary', () => {
    const { rerender } = render(boundary(true));
    expect(screen.getByRole('alert')).toBeInTheDocument();

    rerender(boundary(false));
    fireEvent.click(screen.getByRole('button', { name: 'Retry' }));

    expect(screen.getByText('recovered content')).toBeInTheDocument();
    expect(screen.queryByRole('alert')).not.toBeInTheDocument();
  });

  it('clears a caught error when remounted with a new key', () => {
    const { rerender } = render(boundary(true, '/a'));
    expect(screen.getByRole('alert')).toBeInTheDocument();

    rerender(boundary(false, '/b'));

    expect(screen.getByText('recovered content')).toBeInTheDocument();
    expect(screen.queryByRole('alert')).not.toBeInTheDocument();
  });

  describe('stale chunk after a deploy', () => {
    const reload = vi.fn();
    const realLocation = window.location;
    const chunkBomb = () => {
      throw new TypeError('Failed to fetch dynamically imported module: /assets/a-1.js');
    };

    beforeEach(() => {
      reload.mockClear();
      window.sessionStorage.clear();
      Object.defineProperty(window, 'location', {
        configurable: true,
        value: { ...realLocation, reload },
      });
    });

    afterEach(() => {
      Object.defineProperty(window, 'location', { configurable: true, value: realLocation });
    });

    it('reloads once automatically, and not again within the window', () => {
      const Chunk: React.FC = () => chunkBomb();
      const view = (key: string) => (
        <MemoryRouter>
          <ErrorBoundary key={key}>
            <Chunk />
          </ErrorBoundary>
        </MemoryRouter>
      );
      const { rerender } = render(view('/a'));
      expect(reload).toHaveBeenCalledTimes(1);

      rerender(view('/b'));
      expect(reload).toHaveBeenCalledTimes(1);
      expect(screen.getByRole('alert')).toHaveTextContent('Something went wrong');
    });

    it('offers a Reload button instead of an in-place retry once the guard blocks', () => {
      window.sessionStorage.setItem('bc:chunk-reload-at', String(Date.now()));
      const Chunk: React.FC = () => chunkBomb();
      render(
        <MemoryRouter>
          <ErrorBoundary>
            <Chunk />
          </ErrorBoundary>
        </MemoryRouter>,
      );
      expect(reload).not.toHaveBeenCalled();
      expect(screen.queryByRole('button', { name: 'Retry' })).not.toBeInTheDocument();

      fireEvent.click(screen.getByRole('button', { name: 'Reload' }));
      expect(reload).toHaveBeenCalledTimes(1);
    });

    it('does not reload for an ordinary render error', () => {
      render(boundary(true));
      expect(reload).not.toHaveBeenCalled();
    });
  });
});
