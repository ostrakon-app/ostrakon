import { fireEvent, render, screen } from '@testing-library/react';
import React from 'react';
import { I18nextProvider } from 'react-i18next';
import { MemoryRouter, useLocation, useNavigate } from 'react-router-dom';
import { useChartControls } from '@/presentation/hooks/useChartControls';
import { usePageRange } from '@/presentation/hooks/usePageRange';
import i18n from '@/shared/i18n';
import { PageRangePicker } from '../PageRangePicker';

const Harness: React.FC = () => {
  const controls = useChartControls({ range: usePageRange() });
  const location = useLocation();
  const navigate = useNavigate();
  return (
    <>
      <PageRangePicker range={controls} />
      <output data-testid="search">{location.search}</output>
      <output data-testid="interval">{controls.interval}</output>
      {/* eslint-disable-next-line i18next/no-literal-string */}
      <button type="button" onClick={() => navigate(-1)}>
        back
      </button>
    </>
  );
};

const renderPicker = (initial = '/trigger/t1?tab=overview') =>
  render(
    <I18nextProvider i18n={i18n}>
      <MemoryRouter initialEntries={[initial]}>
        <Harness />
      </MemoryRouter>
    </I18nextProvider>,
  );

const search = () => screen.getByTestId('search').textContent;
const checked = () =>
  screen.getAllByRole('radio').find((radio) => radio.getAttribute('aria-checked') === 'true');

describe('PageRangePicker', () => {
  it('offers 1h, 24h, 7d, 30d and custom, 24h by default', () => {
    renderPicker();

    expect(screen.getAllByRole('radio').map((radio) => radio.textContent)).toEqual([
      '1h',
      '24h',
      '7d',
      '30d',
      'Custom',
    ]);
    expect(checked()).toHaveTextContent('24h');
  });

  it('writes the preset to the URL and keeps the other params', () => {
    renderPicker();

    fireEvent.click(screen.getByRole('radio', { name: '7d' }));

    expect(search()).toBe('?tab=overview&range=7d');
    expect(checked()).toHaveTextContent('7d');
  });

  it('reads the range from the URL on load', () => {
    renderPicker('/trigger/t1?range=30d');

    expect(checked()).toHaveTextContent('30d');
  });

  it('follows the browser back button', () => {
    renderPicker();

    fireEvent.click(screen.getByRole('radio', { name: '7d' }));
    fireEvent.click(screen.getByRole('radio', { name: '1h' }));
    fireEvent.click(screen.getByRole('button', { name: 'back' }));

    expect(checked()).toHaveTextContent('7d');
    fireEvent.click(screen.getByRole('button', { name: 'back' }));
    expect(checked()).toHaveTextContent('24h');
  });

  it('keeps the interval inside what the range allows', () => {
    renderPicker();
    expect(screen.getByTestId('interval')).toHaveTextContent('1h');

    fireEvent.click(screen.getByRole('radio', { name: '30d' }));

    expect(screen.getByTestId('interval')).toHaveTextContent('6h');
  });

  it('applies a custom window to the URL', () => {
    renderPicker();

    fireEvent.click(screen.getByRole('radio', { name: 'Custom' }));
    fireEvent.change(screen.getByLabelText('From'), { target: { value: '2026-01-01' } });
    fireEvent.change(screen.getByLabelText('To'), { target: { value: '2026-01-10' } });
    fireEvent.click(screen.getByRole('button', { name: 'Apply' }));

    expect(search()).toBe('?tab=overview&from=2026-01-01&to=2026-01-10');
    expect(checked()).toHaveTextContent('Custom');
  });

  it('refuses a custom window longer than 30 days and a reversed one', () => {
    renderPicker();

    fireEvent.click(screen.getByRole('radio', { name: 'Custom' }));
    fireEvent.change(screen.getByLabelText('From'), { target: { value: '2026-01-01' } });
    fireEvent.change(screen.getByLabelText('To'), { target: { value: '2026-03-01' } });

    expect(screen.getByRole('alert')).toHaveTextContent('30 days');
    expect(screen.getByRole('button', { name: 'Apply' })).toBeDisabled();

    fireEvent.change(screen.getByLabelText('To'), { target: { value: '2025-12-01' } });
    expect(screen.getByRole('alert')).toHaveTextContent('start day');
    expect(search()).toBe('?tab=overview');
  });
});
