import { render, screen } from '@testing-library/react';
import React from 'react';
import { I18nextProvider } from 'react-i18next';
import i18n from '@/shared/i18n';
import { Logo } from '../Logo';

const renderLogo = (ui: React.ReactElement) =>
  render(<I18nextProvider i18n={i18n}>{ui}</I18nextProvider>);

describe('Logo', () => {
  it('is an image labelled with the brand name', () => {
    renderLogo(<Logo />);

    expect(screen.getByRole('img', { name: 'Ostrakon' })).toBeInTheDocument();
  });

  it('is hidden from assistive tech when the name is written next to it', () => {
    const { container } = renderLogo(<Logo aria-hidden />);

    expect(screen.queryByRole('img')).not.toBeInTheDocument();
    expect(container.querySelector('svg')).toHaveAttribute('aria-hidden', 'true');
  });

  it('cuts the engraving out of the shard with a mask', () => {
    const { container } = renderLogo(<Logo />);
    const mask = container.querySelector('mask');

    expect(mask).not.toBeNull();
    expect(container.querySelector('polygon')).toHaveAttribute('mask', `url(#${mask?.id})`);
  });
});
