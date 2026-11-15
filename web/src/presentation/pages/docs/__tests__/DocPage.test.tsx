import { render, screen } from '@testing-library/react';
import React from 'react';
import { MemoryRouter, Route, Routes } from 'react-router-dom';
import '@/shared/i18n';
import { DocPage } from '../DocPage';

const renderGuide = (slug: string) =>
  render(
    <MemoryRouter initialEntries={[`/docs/guides/${slug}`]}>
      <Routes>
        <Route path="/docs/guides/:slug" element={<DocPage kind="guide" />} />
      </Routes>
    </MemoryRouter>
  );

describe('DocPage', () => {
  it('renders the bundled markdown from the repo docs folder', () => {
    renderGuide('getting-started');

    expect(screen.getByRole('heading', { name: 'Getting Started' })).toBeInTheDocument();
    expect(screen.getByText('Prérequis')).toBeInTheDocument();
  });

  it('renders the not found state for an unknown slug', () => {
    renderGuide('does-not-exist');

    expect(screen.getByText('Page not found')).toBeInTheDocument();
  });
});
