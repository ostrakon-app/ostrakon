import { render, screen } from '@testing-library/react';
import React from 'react';
import type { ChartControlsState } from '@/presentation/hooks/useChartControls';
import { GeoCard } from '../GeoCard';

const mocks = vi.hoisted(() => ({ useGeoStats: vi.fn() }));

vi.mock('react-i18next', () => ({
  useTranslation: () => ({ t: (key: string) => key, i18n: { language: 'en' } }),
}));

vi.mock('@/presentation/hooks/useGeoStats', () => ({ useGeoStats: mocks.useGeoStats }));

vi.mock('@/presentation/components/features/GeoMap', () => ({
  GeoMap: () => <div data-testid="geo-map" />,
}));

const controls = {
  queryParams: { from: 'now-7d', to: undefined, interval: '1d' },
} as unknown as ChartControlsState;

describe('GeoCard', () => {
  beforeEach(() => {
    mocks.useGeoStats.mockReset();
    mocks.useGeoStats.mockReturnValue({
      data: { countries: { FR: 10, US: 30, DE: 20, JP: 5, BR: 4, IT: 1 }, cities: [] },
      isLoading: false,
      isError: false,
    });
  });

  it('queries the scope with the controls range and lists the top 5 countries', () => {
    render(<GeoCard scopeType="group" scopeId="g1" controls={controls} />);

    expect(mocks.useGeoStats).toHaveBeenCalledWith('group', 'g1', {
      from: 'now-7d',
      to: undefined,
    });
    expect(screen.getByText('geo.title')).toBeInTheDocument();
    expect(screen.getByTestId('geo-map')).toBeInTheDocument();
    const items = screen.getAllByRole('listitem');
    expect(items).toHaveLength(5);
    expect(items[0]).toHaveTextContent('United States');
    expect(items[0]).toHaveTextContent('30');
    expect(screen.queryByText('Italy')).not.toBeInTheDocument();
  });

  it('shows an error note when the request fails', () => {
    mocks.useGeoStats.mockReturnValue({ data: undefined, isLoading: false, isError: true });
    render(<GeoCard scopeType="trigger" scopeId="t1" controls={controls} />);
    expect(screen.getByText('geo.error')).toBeInTheDocument();
  });
});
