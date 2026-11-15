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
});
