import { render, screen } from '@testing-library/react';
import React from 'react';
import { GeoStatsMap } from '../GeoStatsMap';

vi.mock('react-i18next', () => ({
  useTranslation: () => ({ t: (key: string) => key, i18n: { language: 'en' } }),
}));

const geoMocks = vi.hoisted(() => ({ useGeoStats: vi.fn() }));
vi.mock('@/presentation/hooks/useGeoStats', () => ({ useGeoStats: geoMocks.useGeoStats }));

const render_ = () => render(<GeoStatsMap scopeType="trigger" scopeId="t1" params={{}} />);

describe('GeoStatsMap', () => {
  it.each([403, 404])('shows the empty state when the scope answers %i', (status) => {
    geoMocks.useGeoStats.mockReturnValue({
      data: undefined,
      isLoading: false,
      isError: true,
      error: Object.assign(new Error('gone'), { status }),
    });
    render_();
    expect(screen.getByText('geo.empty')).toBeInTheDocument();
    expect(screen.queryByText('geo.error')).not.toBeInTheDocument();
  });

  it('still reports a server failure', () => {
    geoMocks.useGeoStats.mockReturnValue({
      data: undefined,
      isLoading: false,
      isError: true,
      error: Object.assign(new Error('boom'), { status: 500 }),
    });
    render_();
    expect(screen.getByText('geo.error')).toBeInTheDocument();
  });
});
