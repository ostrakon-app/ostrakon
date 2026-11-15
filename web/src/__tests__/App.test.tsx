import { render, screen } from '@testing-library/react';
import React from 'react';
import '@/shared/i18n';
import App from '../App';

// The landing page is the first route rendered at `/`; making it throw proves
// the router-level boundary catches a page error.
vi.mock('@/presentation/pages', async (importOriginal) => {
  const actual = await importOriginal<typeof import('@/presentation/pages')>();
  return {
    ...actual,
    LandingPage: () => {
      throw new Error('landing exploded');
    },
  };
});

describe('App error boundary', () => {
  beforeEach(() => {
    vi.spyOn(console, 'error').mockImplementation(() => {});
    window.location.hash = '#/';
  });

  afterEach(() => {
    vi.restoreAllMocks();
    window.location.hash = '';
  });

  it('shows the router-level fallback when a page throws', () => {
    render(<App />);

    expect(screen.getByRole('alert')).toHaveTextContent('Something went wrong');
    expect(screen.getByRole('link', { name: 'Go to dashboard' })).toBeInTheDocument();
  });
});
