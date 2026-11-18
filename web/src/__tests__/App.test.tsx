import { render, screen, waitFor } from '@testing-library/react';
import React from 'react';
import '@/shared/i18n';
import App from '../App';

// The landing page is the first route rendered at `/`; making it throw proves
// the router-level boundary catches a page error, including from a lazy chunk.
vi.mock('@/presentation/pages/LandingPage', () => ({
  LandingPage: () => {
    throw new Error('landing exploded');
  },
}));

describe('App error boundary', () => {
  beforeEach(() => {
    vi.spyOn(console, 'error').mockImplementation(() => {});
    window.location.hash = '#/';
  });

  afterEach(() => {
    vi.restoreAllMocks();
    window.location.hash = '';
  });

  it('shows the router-level fallback when a page throws', async () => {
    render(<App />);

    expect(await screen.findByRole('alert')).toHaveTextContent('Something went wrong');
    expect(screen.getByRole('link', { name: 'Go to dashboard' })).toBeInTheDocument();
  });
});

describe('App lazy routes', () => {
  beforeEach(() => {
    window.location.hash = '#/auth/login';
  });

  afterEach(() => {
    window.location.hash = '';
  });

  it('shows the spinner fallback, then the page once its chunk resolves', async () => {
    render(<App />);

    expect(screen.getByRole('status')).toBeInTheDocument();
    await waitFor(() => expect(screen.queryByRole('status')).not.toBeInTheDocument());
    expect(screen.getByRole('heading', { level: 1 })).toBeInTheDocument();
  });
});
