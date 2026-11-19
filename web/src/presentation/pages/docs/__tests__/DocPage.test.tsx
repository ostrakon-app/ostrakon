import { act, fireEvent, render, screen } from '@testing-library/react';
import React from 'react';
import { MemoryRouter, Route, Routes, useLocation } from 'react-router-dom';
import i18n from '@/shared/i18n';
import { DocPage } from '../DocPage';

const Location: React.FC = () => <div data-testid="loc">{useLocation().pathname}</div>;

const renderGuide = (slug: string) =>
  render(
    <MemoryRouter initialEntries={[`/docs/guides/${slug}`]}>
      <Routes>
        <Route
          path="/docs/guides/:slug"
          element={
            <>
              <DocPage kind="guide" />
              <Location />
            </>
          }
        />
      </Routes>
    </MemoryRouter>
  );

describe('DocPage', () => {
  afterEach(async () => {
    await act(async () => {
      await i18n.changeLanguage('en');
    });
  });

  it('renders the bundled markdown in the UI language', async () => {
    await act(async () => {
      await i18n.changeLanguage('en');
    });
    renderGuide('getting-started');

    expect(screen.getByRole('heading', { name: 'Getting Started' })).toBeInTheDocument();
    expect(screen.getByText('Prerequisites')).toBeInTheDocument();
  });

  it('switches the guide without a reload when the language changes', async () => {
    await act(async () => {
      await i18n.changeLanguage('en');
    });
    renderGuide('getting-started');
    expect(screen.getByText('Prerequisites')).toBeInTheDocument();

    await act(async () => {
      await i18n.changeLanguage('fr');
    });

    expect(screen.getByText('Prérequis')).toBeInTheDocument();
    expect(screen.queryByText('Prerequisites')).not.toBeInTheDocument();
  });

  it('renders the not found state for an unknown slug', () => {
    renderGuide('does-not-exist');

    expect(screen.getByText('Page not found')).toBeInTheDocument();
  });

  it.each(['en', 'fr'])('follows an internal guide link through the router (%s)', async (lang) => {
    await act(async () => {
      await i18n.changeLanguage(lang);
    });
    renderGuide('getting-started');

    const link = document.querySelector<HTMLAnchorElement>('article a[href$="/docs/guides/events"]');
    expect(link).not.toBeNull();
    expect(fireEvent.click(link as HTMLAnchorElement)).toBe(false);

    expect(screen.getByTestId('loc')).toHaveTextContent('/docs/guides/events');
  });
});
