import React from 'react';

// Per-test knobs, read by the mocked chunks below. Everything the tests touch (React,
// Testing Library, the stores, sonner, App's module-level lazy modal) is re-imported
// through setup() after vi.resetModules(), so no module state leaks between tests.
const ctl = vi.hoisted(() => ({
  authChunk: Promise.resolve() as Promise<void>,
  triggersChunkError: null as Error | null,
  modalRenderError: null as Error | null,
}));

// The auth chunk resolves when the test says so (deterministic spinner assertion).
vi.mock('@/presentation/pages/auth', async () => {
  await ctl.authChunk;
  return { AuthPage: () => <h1>{'Login'}</h1> };
});

vi.mock('@/presentation/pages/triggers', () => ({
  // A getter that throws rejects the lazy import, like a stale hashed chunk would.
  get CreateTriggerModal() {
    if (ctl.triggersChunkError) throw ctl.triggersChunkError;
    return () => {
      if (ctl.modalRenderError) throw ctl.modalRenderError;
      return <div data-testid="create-modal" />;
    };
  },
}));

// The landing page is the first route rendered at `/`; making it throw proves
// the router-level boundary catches a page error, including from a lazy chunk.
vi.mock('@/presentation/pages/LandingPage', () => ({
  LandingPage: () => {
    throw new Error('landing exploded');
  },
}));

const reload = vi.fn();
const realLocation = window.location;
let cleanup: () => void = () => {};

beforeEach(() => {
  ctl.authChunk = Promise.resolve();
  ctl.triggersChunkError = null;
  ctl.modalRenderError = null;
  reload.mockReset();
  window.sessionStorage.clear();
  Object.defineProperty(window, 'location', {
    configurable: true,
    value: { ...realLocation, reload },
  });
  vi.spyOn(console, 'error').mockImplementation(() => {});
});

afterEach(() => {
  cleanup();
  Object.defineProperty(window, 'location', { configurable: true, value: realLocation });
  vi.restoreAllMocks();
  window.location.hash = '';
});

async function setup(hash: string) {
  vi.resetModules();
  await import('@/shared/i18n');
  const rtl = await import('@testing-library/react');
  const { useCreateTriggerModalStore } = await import('@/presentation/stores/createTriggerModalStore');
  const { default: App } = await import('../App');
  cleanup = rtl.cleanup;
  window.location.hash = hash;
  return { ...rtl, App, modal: useCreateTriggerModalStore };
}

describe('App error boundary', () => {
  it('shows the router-level fallback when a page throws', async () => {
    const { render, screen, App } = await setup('#/');
    render(<App />);

    expect(await screen.findByRole('alert')).toHaveTextContent('Something went wrong');
    expect(screen.getByRole('link', { name: 'Go to dashboard' })).toBeInTheDocument();
  });
});

describe('App lazy routes', () => {
  it('shows the spinner fallback, then the page once its chunk resolves', async () => {
    let resolveChunk!: () => void;
    ctl.authChunk = new Promise<void>((resolve) => {
      resolveChunk = resolve;
    });
    const { render, screen, act, App } = await setup('#/auth/login');
    render(<App />);

    expect(screen.getByRole('status')).toBeInTheDocument();
    expect(screen.queryByRole('heading', { level: 1 })).not.toBeInTheDocument();

    await act(async () => resolveChunk());

    expect(await screen.findByRole('heading', { level: 1 })).toBeInTheDocument();
    expect(screen.queryByRole('status')).not.toBeInTheDocument();
  });
});

describe('App create-trigger modal chunk failure', () => {
  it('keeps the app mounted when the modal chunk fails to load, then retries', async () => {
    ctl.triggersChunkError = new Error('Failed to fetch dynamically imported module');
    const { render, screen, act, waitFor, modal, App } = await setup('#/auth/login');
    render(<App />);
    await screen.findByRole('heading', { level: 1 });

    act(() => modal.getState().open());

    await waitFor(() => expect(modal.getState().isOpen).toBe(false));
    expect(screen.getByRole('heading', { level: 1 })).toBeInTheDocument();
    expect(screen.queryByRole('alert')).not.toBeInTheDocument();

    // A later click really re-attempts the import.
    ctl.triggersChunkError = null;
    act(() => modal.getState().open());
    expect(await screen.findByTestId('create-modal')).toBeInTheDocument();
  });

  // vitest wraps a rejected import (its message is no longer the chunk one), so the
  // chunk-vs-other split is exercised through render-time throws.
  it('reloads once when the modal throws a stale-chunk error at render time', async () => {
    ctl.modalRenderError = new TypeError('Failed to fetch dynamically imported module: /a.js');
    const { render, screen, act, waitFor, modal, App } = await setup('#/auth/login');
    render(<App />);
    await screen.findByRole('heading', { level: 1 });

    act(() => modal.getState().open());

    await waitFor(() => expect(modal.getState().isOpen).toBe(false));
    expect(reload).toHaveBeenCalledTimes(1);
    expect(screen.queryByText('Something went wrong')).not.toBeInTheDocument();
  });

  it('offers a reload toast when the guard refuses a second reload', async () => {
    ctl.modalRenderError = new TypeError('Failed to fetch dynamically imported module: /a.js');
    // A reload just happened: the guard refuses another one.
    window.sessionStorage.setItem('bc:chunk-reload-at', String(Date.now()));
    const { render, screen, act, waitFor, fireEvent, modal, App } = await setup('#/auth/login');
    render(<App />);
    await screen.findByRole('heading', { level: 1 });

    act(() => modal.getState().open());

    await waitFor(() => expect(modal.getState().isOpen).toBe(false));
    expect(reload).not.toHaveBeenCalled();
    expect(await screen.findByText('A new version is available. Reload to continue.')).toBeInTheDocument();

    fireEvent.click(await screen.findByRole('button', { name: 'Reload' }));
    expect(reload).toHaveBeenCalledTimes(1);
  });

  it('reports a render error from the modal instead of closing silently', async () => {
    ctl.modalRenderError = new Error('modal exploded');
    const { render, screen, act, waitFor, modal, App } = await setup('#/auth/login');
    render(<App />);
    await screen.findByRole('heading', { level: 1 });

    act(() => modal.getState().open());

    await waitFor(() => expect(modal.getState().isOpen).toBe(false));
    expect(await screen.findByText('Something went wrong')).toBeInTheDocument();
    expect(reload).not.toHaveBeenCalled();
    expect(screen.getByRole('heading', { level: 1 })).toBeInTheDocument();
  });
});
