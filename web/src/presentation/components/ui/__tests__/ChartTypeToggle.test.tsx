import { fireEvent, render, screen } from '@testing-library/react';
import React from 'react';
import { I18nextProvider } from 'react-i18next';
import i18n from '@/shared/i18n';
import { ChartTypeToggle } from '../ChartTypeToggle';

describe('ChartTypeToggle', () => {
  it('offers bar, line and area and reports the selected type', () => {
    const onChange = vi.fn();

    render(
      <I18nextProvider i18n={i18n}>
        <ChartTypeToggle value="bar" onChange={onChange} />
      </I18nextProvider>,
    );

    expect(screen.getByRole('radiogroup', { name: 'Chart type' })).toBeInTheDocument();
    expect(screen.getByRole('radio', { name: 'Bar' })).toHaveAttribute('aria-checked', 'true');
    expect(screen.getByRole('radio', { name: 'Line' })).toHaveAttribute('aria-checked', 'false');

    fireEvent.click(screen.getByRole('radio', { name: 'Area' }));

    expect(onChange).toHaveBeenCalledWith('area');
  });

  it('only offers the types it is given', () => {
    const onChange = vi.fn();

    render(
      <I18nextProvider i18n={i18n}>
        <ChartTypeToggle value="bar" onChange={onChange} types={['bar', 'line']} />
      </I18nextProvider>,
    );

    expect(screen.getAllByRole('radio')).toHaveLength(2);
    expect(screen.queryByRole('radio', { name: 'Area' })).not.toBeInTheDocument();
  });
});
