import { render, screen } from '@testing-library/react';
import React from 'react';
import { MemoryRouter } from 'react-router-dom';
import '@/shared/i18n';
import { DocsOverview } from '../DocsOverview';

const renderOverview = () =>
  render(
    <MemoryRouter>
      <DocsOverview />
    </MemoryRouter>
  );

describe('DocsOverview', () => {
  it('renders the design v4 overview with quick start steps, guides and API reference cards', () => {
    renderOverview();

    expect(screen.getByRole('heading', { name: 'BeCounted documentation' })).toBeInTheDocument();
    expect(screen.getByRole('heading', { name: 'Quick start' })).toBeInTheDocument();
    expect(screen.getByText('Create an account')).toBeInTheDocument();
    expect(screen.getByText('Create a trigger')).toBeInTheDocument();
    expect(screen.getByText('Send an event')).toBeInTheDocument();
    expect(screen.getByText('cURL')).toBeInTheDocument();
    expect(screen.getByRole('heading', { name: 'Guides' })).toBeInTheDocument();
    expect(screen.getByText('Getting started')).toBeInTheDocument();
    expect(screen.getByText('Triggers & events')).toBeInTheDocument();
    expect(screen.getByRole('heading', { name: 'API reference' })).toBeInTheDocument();
    expect(screen.getByText('Organizations')).toBeInTheDocument();
    expect(screen.getByRole('heading', { name: 'Base URL' })).toBeInTheDocument();
  });
});
