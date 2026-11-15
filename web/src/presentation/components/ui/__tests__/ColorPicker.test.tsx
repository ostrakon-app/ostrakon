import { fireEvent, render, screen } from '@testing-library/react';
import React from 'react';
import { I18nextProvider } from 'react-i18next';
import i18n from '@/shared/i18n';
import { ColorPicker } from '../ColorPicker';

const colors = [
  { value: 'red', label: 'Red', hex: '#ef4444' },
  { value: 'blue', label: 'Blue', hex: '#3b82f6' },
];

describe('ColorPicker', () => {
  it('selects a color via the radiogroup', () => {
    const onChange = vi.fn();

    render(
      <I18nextProvider i18n={i18n}>
        <ColorPicker colors={colors} value="red" onChange={onChange} />
      </I18nextProvider>,
    );

    fireEvent.click(screen.getByRole('radio', { name: 'Blue' }));

    expect(onChange).toHaveBeenCalledWith('blue');
  });
});
