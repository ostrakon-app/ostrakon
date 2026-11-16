import { act, renderHook } from '@testing-library/react';
import { useChartControls } from '../useChartControls';

const day = (iso: string) => new Date(iso);

describe('useChartControls', () => {
  it('applies defaults for range, interval and chart type', () => {
    const { result } = renderHook(() =>
      useChartControls({ defaults: { timeRange: '7d', interval: '1d', chartType: 'line' } }),
    );

    expect(result.current.timeRange).toBe('7d');
    expect(result.current.interval).toBe('1d');
    expect(result.current.chartType).toBe('line');
  });

  it('derives a custom time range when only a custom range default is given', () => {
    const { result } = renderHook(() =>
      useChartControls({
        defaults: {
          customRange: {
            from: day('2026-01-01T00:00:00.000Z'),
            to: day('2026-01-03T00:00:00.000Z'),
          },
        },
      }),
    );

    expect(result.current.timeRange).toBe('custom');
    expect(result.current.queryParams.to).toBe('2026-01-03T00:00:00.000Z');
  });

  it('keeps the interval when it stays allowed after a range change', () => {
    const { result } = renderHook(() =>
      useChartControls({ defaults: { timeRange: '24h', interval: '1d' } }),
    );

    act(() => result.current.setTimeRange('90d'));

    expect(result.current.timeRange).toBe('90d');
    expect(result.current.interval).toBe('1d');
  });

  it('re-adjusts the interval when it is no longer allowed for the new range', () => {
    const { result } = renderHook(() =>
      useChartControls({ defaults: { timeRange: '24h', interval: '1h' } }),
    );

    act(() => result.current.setTimeRange('1y'));

    expect(result.current.timeRange).toBe('1y');
    expect(result.current.interval).toBe('30d');
  });

  it('exposes relative query params with the resolved interval', () => {
    const { result } = renderHook(() =>
      useChartControls({ defaults: { timeRange: '7d', interval: '1h' } }),
    );

    expect(result.current.queryParams).toEqual({ from: 'now-168h', interval: '1h' });
  });

  it('exposes from/to query params for a custom range', () => {
    const { result } = renderHook(() => useChartControls());

    act(() => result.current.setTimeRange('custom'));
    act(() =>
      result.current.setCustomRange({
        from: day('2026-01-01T00:00:00.000Z'),
        to: day('2026-01-03T00:00:00.000Z'),
      }),
    );

    expect(result.current.queryParams).toEqual({
      from: '2026-01-01T00:00:00.000Z',
      to: '2026-01-03T00:00:00.000Z',
      interval: '1h',
    });
  });

  it('re-adjusts the interval when a wider custom range is applied', () => {
    const { result } = renderHook(() => useChartControls());

    act(() => result.current.setTimeRange('custom'));
    act(() =>
      result.current.setCustomRange({
        from: day('2026-01-01T00:00:00.000Z'),
        to: day('2026-07-20T00:00:00.000Z'),
      }),
    );

    expect(result.current.interval).toBe('30d');
  });

  it('falls back to the default window when custom has no usable range', () => {
    const { result } = renderHook(() => useChartControls());

    act(() => result.current.setTimeRange('custom'));

    expect(result.current.queryParams).toEqual({ from: 'now-24h', interval: '1h' });
  });
});
