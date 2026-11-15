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

    expect(screen.getAllByRole('button')).toHaveLength(3);
    expect(screen.getByRole('button', { name: 'Bar' })).toHaveAttribute('aria-pressed', 'true');
    expect(screen.getByRole('button', { name: 'Line' })).toHaveAttribute('aria-pressed', 'false');

    fireEvent.click(screen.getByRole('button', { name: 'Area' }));

    expect(onChange).toHaveBeenCalledWith('area');
  });

  it('only offers the types it is given', () => {
    const onChange = vi.fn();

    render(
      <I18nextProvider i18n={i18n}>
        <ChartTypeToggle value="bar" onChange={onChange} types={['bar', 'line']} />
      </I18nextProvider>,
    );

    expect(screen.getAllByRole('button')).toHaveLength(2);
    expect(screen.queryByRole('button', { name: 'Area' })).not.toBeInTheDocument();
  });
});
