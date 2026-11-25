import { render, screen } from '@testing-library/react';
import React from 'react';
import { MemoryRouter, Route, Routes } from 'react-router-dom';
import '@/shared/i18n';
import { DocsPage } from '../DocsPage';

describe('former guide routes', () => {
  it('points #/docs/guides/<slug> at the same guide on the docs site', () => {
    render(
      <MemoryRouter initialEntries={['/docs/guides/triggers']}>
        <Routes>
          <Route path="/docs/*" element={<DocsPage />} />
        </Routes>
      </MemoryRouter>
    );

    expect(screen.getByRole('heading', { name: 'This guide has moved' })).toBeInTheDocument();
    const link = screen.getByRole('link', { name: /Open the guide/ });
    expect(link).toHaveAttribute('href', 'https://docs.ostrakon.dev/guides/triggers/');
    expect(link).toHaveAttribute('target', '_blank');
    expect(link).toHaveAttribute('rel', 'noopener noreferrer');
  });
});
