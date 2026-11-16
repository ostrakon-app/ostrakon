import { TriggerEvent } from '@/domain/entities/Event';
import {
  aggregateEvents,
  buildPunchcardRows,
  defaultVisualization,
  dimensionLabelKey,
  dimensionValue,
  visualizationsFor,
} from '../exploreData';

// Local timestamps (no trailing Z) keep the assertions timezone-independent.
const event = (time: string, metadata: Record<string, unknown> = {}): TriggerEvent => ({
  time,
  triggerId: 'trigger-1',
  metadata,
});

describe('dimensionValue', () => {
  it('formats hours and weekdays from the event timestamp in local time', () => {
    // 2026-11-16 is a Monday.
    expect(dimensionValue(event('2026-11-16T09:30:00'), 'hour')).toBe('09h');
    expect(dimensionValue(event('2026-11-16T09:30:00'), 'weekday')).toBe('Mon');
  });

  it('uses the provided labels', () => {
    const labels = {
      weekdays: ['L', 'M', 'Me', 'J', 'V', 'S', 'D'],
      hour: (hour: number) => `${hour}:00`,
    };

    expect(dimensionValue(event('2026-11-16T09:30:00'), 'hour', labels)).toBe('9:00');
    expect(dimensionValue(event('2026-11-16T09:30:00'), 'weekday', labels)).toBe('L');
  });

  it('reads metadata keys and ignores missing values', () => {
    expect(dimensionValue(event('2026-11-16T09:30:00', { status: 'ok' }), 'status')).toBe('ok');
    expect(dimensionValue(event('2026-11-16T09:30:00'), 'status')).toBeNull();
    expect(dimensionValue(event('2026-11-16T09:30:00', { status: '' }), 'status')).toBeNull();
  });
});

describe('aggregateEvents', () => {
  it('counts values and sorts by count then label', () => {
    const events = [
      event('2026-11-16T09:00:00', { status: 'ok' }),
      event('2026-11-16T10:00:00', { status: 'ok' }),
      event('2026-11-16T11:00:00', { status: 'fail' }),
      event('2026-11-16T12:00:00', { status: 'warn' }),
    ];

    expect(aggregateEvents(events, 'status')).toEqual([
      { label: 'ok', value: 2 },
      { label: 'fail', value: 1 },
      { label: 'warn', value: 1 },
    ]);
  });

  it('skips events without the dimension', () => {
    const events = [
      event('2026-11-16T09:00:00', { status: 'ok' }),
      event('2026-11-16T10:00:00'),
    ];

    expect(aggregateEvents(events, 'status')).toEqual([{ label: 'ok', value: 1 }]);
  });

  it('keeps hour and weekday buckets in natural order', () => {
    const events = [
      event('2026-11-17T18:00:00'),
      event('2026-11-16T09:00:00'),
      event('2026-11-16T18:00:00'),
    ];

    expect(aggregateEvents(events, 'hour')).toEqual([
      { label: '09h', value: 1 },
      { label: '18h', value: 2 },
    ]);
    expect(aggregateEvents(events, 'weekday')).toEqual([
      { label: 'Mon', value: 2 },
      { label: 'Tue', value: 1 },
    ]);
  });
});

describe('buildPunchcardRows', () => {
  it('builds a Monday-first 24-hour grid in local time', () => {
    const rows = buildPunchcardRows([
      event('2026-11-16T09:00:00'),
      event('2026-11-16T09:30:00'),
      event('2026-11-22T23:00:00'),
    ]);

    expect(rows).toHaveLength(7);
    expect(rows[0].day).toBe('Mon');
    expect(rows[0].cells[9].value).toBe(2);
    expect(rows[6].day).toBe('Sun');
    expect(rows[6].cells[23].value).toBe(1);
    expect(rows[1].cells[9].value).toBe(0);
  });

  it('uses the provided weekday and hour labels', () => {
    const rows = buildPunchcardRows([event('2026-11-16T09:00:00')], {
      weekdays: ['L', 'M', 'Me', 'J', 'V', 'S', 'D'],
      hour: (hour: number) => `${hour}:00`,
    });

    expect(rows[0].day).toBe('L');
    expect(rows[0].cells[9].label).toBe('L 9:00: 1');
  });
});

describe('map visualization options', () => {
  it('offers the map first for the country dimension only', () => {
    expect(visualizationsFor('@country', null)).toEqual(['map', 'bars', 'line', 'donut', 'table']);
    expect(visualizationsFor('hour', null)).not.toContain('map');
    expect(visualizationsFor('env', null)).not.toContain('map');
  });

  it('drops the map when a breakdown is set', () => {
    expect(visualizationsFor('@country', 'env')).toEqual(['heatmap', 'stack']);
  });

  it('defaults to the first option', () => {
    expect(defaultVisualization('@country', null)).toBe('map');
    expect(defaultVisualization('hour', null)).toBe('bars');
    expect(defaultVisualization('@country', 'env')).toBe('heatmap');
  });

  it('reads the country from the server-injected geo key', () => {
    const event = { time: '2026-01-01T10:00:00Z', triggerId: 't', metadata: { _geo_country: 'FR' } };
    expect(dimensionValue(event as never, '@country')).toBe('FR');
  });

  it('labels the country dimension through i18n', () => {
    expect(dimensionLabelKey('@country')).toBe('explore.dimensions.country');
    expect(dimensionLabelKey('env')).toBeNull();
  });
});

describe('@country dimension labels', () => {
  const labels = {
    weekdays: ['Mon', 'Tue', 'Wed', 'Thu', 'Fri', 'Sat', 'Sun'],
    hour: (hour: number) => `${hour}h`,
    country: (code: string) => ({ FR: 'France', DE: 'Germany' })[code] ?? code,
  };
  const events = [
    event('2026-11-16T09:30:00', { _geo_country: 'FR' }),
    event('2026-11-16T10:30:00', { _geo_country: 'FR' }),
    event('2026-11-16T11:30:00', { _geo_country: 'DE' }),
  ];

  it('resolves the ISO code to the country name', () => {
    expect(dimensionValue(events[0], '@country', labels)).toBe('France');
  });

  it('aggregates by country name', () => {
    expect(aggregateEvents(events, '@country', labels)).toEqual([
      { label: 'France', value: 2 },
      { label: 'Germany', value: 1 },
    ]);
  });

  it('keeps the raw code without a country label', () => {
    expect(dimensionValue(events[0], '@country')).toBe('FR');
  });
});
