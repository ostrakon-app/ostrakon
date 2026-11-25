import { render, screen } from '@testing-library/react';
import React from 'react';
import { MemoryRouter } from 'react-router-dom';
import '@/shared/i18n';
import { DocPage } from '../DocPage';

describe('DocPage', () => {
  it('renders the bundled API overview', () => {
    render(
      <MemoryRouter initialEntries={['/docs/api-overview']}>
        <DocPage />
      </MemoryRouter>
    );

    expect(screen.getByRole('heading', { name: 'API Overview' })).toBeInTheDocument();
  });
});
