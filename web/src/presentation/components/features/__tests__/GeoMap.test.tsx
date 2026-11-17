import { fireEvent, render, screen } from '@testing-library/react';
import React from 'react';
import type { GeoStats } from '@/domain/entities/Geo';
import { GeoMap } from '../GeoMap';

// d3-geo and topojson-client are pure computation and run fine in jsdom, so the
// lazy chunk is exercised for real (awaited through Suspense) rather than mocked.
vi.mock('react-i18next', () => ({
  useTranslation: () => ({
    t: (key: string, options?: Record<string, unknown>) =>
      options && 'count' in options ? `${key}:${options.count}` : key,
    i18n: { language: 'en' },
  }),
}));

const geo: GeoStats = {
  countries: { FR: 120, US: 45 },
  cities: [
    { name: 'Rennes', lat: 48.1173, lon: -1.6778, count: 80 },
    { name: 'Paris', lat: 48.85, lon: 2.35, count: 40 },
  ],
};

// The first render of the canvas is cold: dynamic import, then building ~175 country paths and
// the SVG in jsdom. That outlasts findBy's 1s default on a loaded machine (full parallel suite),
// so wait on the map with a bound that only exists to catch a real hang.
const LOAD_TIMEOUT = 15_000;
const mapReady = (options?: { name: string }) =>
  screen.findByRole('img', options, { timeout: LOAD_TIMEOUT });

describe('GeoMap', { timeout: 30_000 }, () => {
  it('shows the empty state when no event is geolocated', () => {
    render(<GeoMap geo={{ countries: {}, cities: [] }} />);
    expect(screen.getByText('geo.empty')).toBeInTheDocument();
    expect(screen.queryByRole('img')).not.toBeInTheDocument();
  });

  it('keeps countries missing from the atlas in a visible other total', async () => {
    const { container } = render(
      <GeoMap geo={{ countries: { FR: 10, XX: 7, ZZ: 3 }, cities: [] }} />,
    );
    await mapReady();

    expect(screen.getByText(/geo.other/)).toHaveTextContent('10');
    expect(container.querySelector('path[data-country="FR"]')).toBeInTheDocument();
  });

  it('shows no other total when every country has a shape', async () => {
    render(<GeoMap geo={geo} />);
    await mapReady();
    expect(screen.queryByText(/geo.other/)).not.toBeInTheDocument();
  });

  it('excludes Antarctica from the map', async () => {
    const { container } = render(<GeoMap geo={geo} />);
    await mapReady();
    expect(container.querySelector('path[data-country="AQ"]')).not.toBeInTheDocument();
  });

  it('offers a screen-reader table of countries sorted by count', async () => {
    render(<GeoMap geo={{ countries: { US: 45, FR: 120 }, cities: [] }} />);
    await mapReady();

    const rows = screen.getAllByRole('row');
    expect(rows).toHaveLength(2);
    expect(rows[0]).toHaveTextContent('France');
    expect(rows[0]).toHaveTextContent('120');
    expect(rows[1]).toHaveTextContent('United States');
  });

  it('treats zero-count buckets as empty', () => {
    render(<GeoMap geo={{ countries: { FR: 0 }, cities: [{ name: 'X', lat: 0, lon: 0, count: 0 }] }} />);
    expect(screen.getByText('geo.empty')).toBeInTheDocument();
  });

  it('renders the choropleth, city dots and legend once the chunk is loaded', async () => {
    const { container } = render(<GeoMap geo={geo} />);

    expect(await mapReady({ name: 'geo.mapLabel' })).toBeInTheDocument();
    expect(container.querySelector('path[data-country="FR"]')).toHaveAttribute('data-count', '120');
    expect(container.querySelector('path[data-country="US"]')).toHaveAttribute('data-count', '45');
    expect(container.querySelector('path[data-country="DE"]')).toHaveAttribute('data-count', '0');
    expect(container.querySelectorAll('circle[data-city]')).toHaveLength(2);
    expect(screen.getByText('geo.legendLow')).toBeInTheDocument();
    expect(screen.getByText('geo.legendHigh')).toBeInTheDocument();
  });

  it('sizes city dots by count', async () => {
    const { container } = render(<GeoMap geo={geo} />);
    await mapReady();
    const big = Number(container.querySelector('circle[data-city="Rennes"]')?.getAttribute('r'));
    const small = Number(container.querySelector('circle[data-city="Paris"]')?.getAttribute('r'));
    expect(big).toBeGreaterThan(small);
  });

  it('shows a tooltip with the country name and count on hover', async () => {
    const { container } = render(<GeoMap geo={geo} />);
    await mapReady();

    fireEvent.mouseMove(container.querySelector('path[data-country="FR"]') as Element);
    expect(screen.getByRole('tooltip')).toHaveTextContent('France');
    expect(screen.getByRole('tooltip')).toHaveTextContent('geo.events:120');

    fireEvent.mouseMove(container.querySelector('circle[data-city="Rennes"]') as Element);
    expect(screen.getByRole('tooltip')).toHaveTextContent('Rennes');
    expect(screen.getByRole('tooltip')).toHaveTextContent('geo.events:80');
  });
});
