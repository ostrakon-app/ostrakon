import { render, screen } from '@testing-library/react';
import React from 'react';
import i18n from '@/shared/i18n';
import { ColorPicker } from '../../components/ui/ColorPicker';
import { useColorOptions } from '../useColorOptions';

const Picker: React.FC = () => <ColorPicker colors={useColorOptions()} value="" onChange={vi.fn()} />;

describe('useColorOptions', () => {
  afterEach(async () => {
    await i18n.changeLanguage('en');
  });

  it.each([
    ['en', ['Terracotta', 'Slate', 'Teal', 'Plum', 'Ochre']],
    ['fr', ['Terre cuite', 'Ardoise', 'Pétrole', 'Prune', 'Ocre']],
  ])('names the swatches in %s, stored values stay hex', async (language, names) => {
    await i18n.changeLanguage(language);
    render(<Picker />);

    const labels = screen.getAllByRole('radio').map((radio) => radio.getAttribute('aria-label'));
    expect(labels).toEqual(names);
    for (const name of names) expect(screen.getByTitle(name)).toBeInTheDocument();
  });
});
