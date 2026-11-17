import { useCallback, useMemo } from 'react';
import { useSearchParams } from 'react-router-dom';
import { PageRange, parsePageRange, writePageRange } from '../../domain/models/pageRange';
import { TimeRange } from '../../shared/constants/config';
import { CustomDateRange } from '../../shared/types/dateRange';

export interface PageRangeState extends PageRange {
  setTimeRange: (range: TimeRange) => void;
  setCustomRange: (range: CustomDateRange) => void;
}

/**
 * The range of a page (trigger or group Overview), kept in the URL so it is
 * shareable, survives a reload and follows the back button (each change is a
 * history entry). Other params, such as `tab`, are left alone.
 */
export function usePageRange(): PageRangeState {
  const [searchParams, setSearchParams] = useSearchParams();
  const range = useMemo(() => parsePageRange(searchParams), [searchParams]);

  const setTimeRange = useCallback(
    (next: TimeRange) => {
      if (next === 'custom') return;
      setSearchParams((params) => writePageRange(params, { timeRange: next, customRange: null }));
    },
    [setSearchParams],
  );

  const setCustomRange = useCallback(
    (next: CustomDateRange) => {
      setSearchParams((params) =>
        writePageRange(params, { timeRange: 'custom', customRange: next }),
      );
    },
    [setSearchParams],
  );

  return { ...range, setTimeRange, setCustomRange };
}
