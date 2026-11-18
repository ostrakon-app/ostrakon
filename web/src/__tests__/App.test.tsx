import { act, render, screen, waitFor } from '@testing-library/react';
import React from 'react';
import '@/shared/i18n';
import { useCreateTriggerModalStore } from '@/presentation/stores/createTriggerModalStore';
import App from '../App';

// The first import of the triggers chunk rejects (stale hashed chunk), later ones resolve.
const triggersImport = vi.hoisted(() => ({ fail: true, renderError: null as Error | null }));
vi.mock('@/presentation/pages/triggers', () => {
  if (triggersImport.fail) {
    triggersImport.fail = false;
    return Promise.reject(new Error('Failed to fetch dynamically imported module'));
  }
  return {
    CreateTriggerModal: () => {
      if (triggersImport.renderError) throw triggersImport.renderError;
      return <div data-testid="create-modal" />;
    },
  };
});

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

describe('App create-trigger modal chunk failure', () => {
  const reload = vi.fn();
  const realLocation = window.location;

  beforeEach(() => {
    reload.mockClear();
    window.sessionStorage.clear();
    Object.defineProperty(window, 'location', {
      configurable: true,
      value: { ...realLocation, reload },
    });
    vi.spyOn(console, 'error').mockImplementation(() => {});
    window.location.hash = '#/auth/login';
  });

  afterEach(() => {
    Object.defineProperty(window, 'location', { configurable: true, value: realLocation });
    useCreateTriggerModalStore.setState({ isOpen: false });
    vi.restoreAllMocks();
    window.location.hash = '';
  });

  it('keeps the app mounted when the modal chunk fails to load', async () => {
    render(<App />);
    await screen.findByRole('heading', { level: 1 });

    act(() => useCreateTriggerModalStore.getState().open());

    await waitFor(() => expect(useCreateTriggerModalStore.getState().isOpen).toBe(false));
    expect(screen.getByRole('heading', { level: 1 })).toBeInTheDocument();
    expect(screen.queryByRole('alert')).not.toBeInTheDocument();

    // A later click really re-attempts the import.
    act(() => useCreateTriggerModalStore.getState().open());
    expect(await screen.findByTestId('create-modal')).toBeInTheDocument();
  });

  // The one-shot rejection above is wrapped by vitest (its message is no longer the
  // chunk one), so the chunk-vs-other split is exercised through render-time throws.
  // These rely on that first test having consumed the failing import.
  it('reloads once when the modal throws a stale-chunk error at render time', async () => {
    render(<App />);
    await screen.findByRole('heading', { level: 1 });
    triggersImport.renderError = new TypeError('Failed to fetch dynamically imported module: /a.js');

    act(() => useCreateTriggerModalStore.getState().open());

    await waitFor(() => expect(useCreateTriggerModalStore.getState().isOpen).toBe(false));
    expect(reload).toHaveBeenCalledTimes(1);
    expect(screen.queryByText('Something went wrong')).not.toBeInTheDocument();
    triggersImport.renderError = null;
  });

  it('reports a render error from the modal instead of closing silently', async () => {
    render(<App />);
    await screen.findByRole('heading', { level: 1 });
    triggersImport.renderError = new Error('modal exploded');

    act(() => useCreateTriggerModalStore.getState().open());

    await waitFor(() => expect(useCreateTriggerModalStore.getState().isOpen).toBe(false));
    expect(await screen.findByText('Something went wrong')).toBeInTheDocument();
    expect(reload).not.toHaveBeenCalled();
    expect(screen.getByRole('heading', { level: 1 })).toBeInTheDocument();
    triggersImport.renderError = null;
  });
});
