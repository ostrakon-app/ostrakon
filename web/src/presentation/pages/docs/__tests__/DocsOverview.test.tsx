import { act, fireEvent, render, screen } from '@testing-library/react';
import React from 'react';
import { MemoryRouter } from 'react-router-dom';
import i18n from '@/shared/i18n';
import { DocsOverview } from '../DocsOverview';

const renderOverview = () =>
  render(
    <MemoryRouter>
      <DocsOverview />
    </MemoryRouter>
  );

describe('DocsOverview', () => {
  afterEach(async () => {
    await act(async () => {
      await i18n.changeLanguage('en');
    });
  });

  it('renders the quick start steps and the API reference cards', () => {
    renderOverview();

    expect(screen.getByRole('heading', { name: 'Ostrakon documentation' })).toBeInTheDocument();
    expect(screen.getByRole('heading', { name: 'Quick start' })).toBeInTheDocument();
    expect(screen.getByText('Create an account')).toBeInTheDocument();
    expect(screen.getByText('cURL')).toBeInTheDocument();
    expect(screen.getByRole('heading', { name: 'API reference' })).toBeInTheDocument();
    expect(screen.getByText('Organizations')).toBeInTheDocument();
    expect(screen.getByRole('heading', { name: 'Base URL' })).toBeInTheDocument();
  });

  it('sends the user guides to the docs site in a new tab', () => {
    renderOverview();

    const link = screen.getByRole('link', { name: /User guides/ });
    expect(link).toHaveAttribute('href', 'https://docs.ostrakon.dev/guides/getting-started/');
    expect(link).toHaveAttribute('target', '_blank');
    expect(link).toHaveAttribute('rel', 'noopener noreferrer');
  });

  it('links the French docs site when the UI is in French', async () => {
    await act(async () => {
      await i18n.changeLanguage('fr');
    });
    renderOverview();

    expect(screen.getByRole('link', { name: /Guides utilisateur/ })).toHaveAttribute(
      'href',
      'https://docs.ostrakon.dev/fr/guides/getting-started/'
    );
  });

  it('exposes the code sample as an accessible tab list', () => {
    renderOverview();

    const tabs = screen.getAllByRole('tab');
    expect(tabs).toHaveLength(3);
    expect(tabs[0]).toHaveAttribute('aria-selected', 'true');
    expect(tabs[1]).toHaveAttribute('aria-selected', 'false');

    fireEvent.keyDown(tabs[0], { key: 'ArrowRight' });

    expect(screen.getAllByRole('tab')[1]).toHaveAttribute('aria-selected', 'true');
    expect(screen.getByRole('tabpanel')).toBeInTheDocument();
  });
});
