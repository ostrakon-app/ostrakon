import { fireEvent, render, screen } from '@testing-library/react';
import React from 'react';
import { I18nextProvider } from 'react-i18next';
import i18n from '@/shared/i18n';
import { useChartControls } from '../../../hooks/useChartControls';
import { ChartControls } from '../ChartControls';

const Harness: React.FC = () => {
  const controls = useChartControls();
  return <ChartControls controls={controls} />;
};

const renderControls = () =>
  render(
    <I18nextProvider i18n={i18n}>
      <Harness />
    </I18nextProvider>,
  );

describe('ChartControls', () => {
  beforeEach(() => {
    window.umami = { track: vi.fn() };
  });

  afterEach(() => {
    delete window.umami;
  });

  it('renders the range, interval and chart type controls', () => {
    renderControls();

    expect(screen.getByRole('combobox', { name: 'Time range' })).toHaveTextContent('24h');
    expect(screen.getByRole('combobox', { name: 'Interval' })).toHaveTextContent('1h');
    expect(screen.getByRole('radiogroup', { name: 'Chart type' })).toBeInTheDocument();
    expect(screen.getByRole('radio', { name: 'Bar' })).toHaveAttribute('aria-checked', 'true');
  });

  it('selects a range and tracks the change', () => {
    renderControls();

    fireEvent.click(screen.getByRole('combobox', { name: 'Time range' }));
    fireEvent.click(screen.getByRole('option', { name: '7d' }));

    expect(screen.getByRole('combobox', { name: 'Time range' })).toHaveTextContent('7d');
    expect(window.umami!.track).toHaveBeenCalledWith('time-range-change', { range: '7d' });
  });

  it('offers only the intervals allowed for the selected range', () => {
    renderControls();

    fireEvent.click(screen.getByRole('combobox', { name: 'Interval' }));

    expect(screen.getAllByRole('option')).toHaveLength(7);
    expect(screen.queryByRole('option', { name: '1m' })).not.toBeInTheDocument();
    expect(screen.getByRole('option', { name: '30m' })).toBeInTheDocument();
  });

  it('widens the interval options when a finer range is selected', () => {
    renderControls();

    fireEvent.click(screen.getByRole('combobox', { name: 'Time range' }));
    fireEvent.click(screen.getByRole('option', { name: '1h' }));

    fireEvent.click(screen.getByRole('combobox', { name: 'Interval' }));
    expect(screen.getByRole('option', { name: '1m' })).toBeInTheDocument();
  });

  it('switches the chart type and tracks the change', () => {
    renderControls();

    fireEvent.click(screen.getByRole('radio', { name: 'Area' }));

    expect(screen.getByRole('radio', { name: 'Area' })).toHaveAttribute('aria-checked', 'true');
    expect(window.umami!.track).toHaveBeenCalledWith('chart-type-change', { type: 'area' });
  });

  it('opens the custom range picker without committing custom', () => {
    renderControls();

    fireEvent.click(screen.getByRole('combobox', { name: 'Time range' }));
    fireEvent.click(screen.getByRole('button', { name: 'Custom' }));

    expect(screen.getByLabelText('From')).toBeInTheDocument();
    expect(screen.getByLabelText('To')).toBeInTheDocument();
    expect(screen.getByRole('button', { name: 'Apply' })).toBeInTheDocument();
    expect(screen.getByRole('combobox', { name: 'Time range' })).toHaveTextContent('24h');
    expect(window.umami!.track).not.toHaveBeenCalledWith('time-range-change', { range: 'custom' });
  });

  it('applies a custom range, tracks it and closes the picker', () => {
    renderControls();

    fireEvent.click(screen.getByRole('combobox', { name: 'Time range' }));
    fireEvent.click(screen.getByRole('button', { name: 'Custom' }));

    fireEvent.change(screen.getByLabelText('From'), { target: { value: '2026-01-01' } });
    fireEvent.change(screen.getByLabelText('To'), { target: { value: '2026-01-03' } });
    fireEvent.click(screen.getByRole('button', { name: 'Apply' }));

    expect(screen.queryByLabelText('From')).not.toBeInTheDocument();
    expect(window.umami!.track).toHaveBeenCalledWith('time-range-change', { range: 'custom' });
    expect(screen.getByRole('combobox', { name: 'Time range' })).not.toHaveTextContent('Custom');
  });
});
