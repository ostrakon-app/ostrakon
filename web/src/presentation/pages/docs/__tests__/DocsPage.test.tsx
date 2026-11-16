import { render, screen } from '@testing-library/react';
import React from 'react';
import { MemoryRouter, Route, Routes } from 'react-router-dom';
import '@/shared/i18n';
import { DocsPage } from '../DocsPage';

const renderPage = () =>
  render(
    <MemoryRouter initialEntries={['/docs']}>
      <Routes>
        <Route path="/docs/*" element={<DocsPage />} />
      </Routes>
    </MemoryRouter>
  );

describe('DocsPage', () => {
  it('pins the desktop sidebar below the header using the layout tokens', () => {
    renderPage();

    const aside = screen.getByRole('complementary');

    expect(aside.className).toContain('md:sticky');
    expect(aside.className).toContain('md:top-[var(--header-overlap)]');
    expect(aside.className).toContain('md:max-h-[calc(100vh-var(--header-height)-var(--footer-height))]');
  });

  it('keeps the mobile sidebar toggle available on small screens', () => {
    renderPage();

    const toggle = screen.getByRole('button', { name: 'Open documentation navigation' });

    expect(toggle.className).toContain('md:hidden');
  });
});
