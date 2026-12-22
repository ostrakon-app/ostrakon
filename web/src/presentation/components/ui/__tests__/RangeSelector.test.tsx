import { fireEvent, render, screen } from '@testing-library/react';
import { useState } from 'react';
import type { TimeRange } from '@/shared/constants/config';
import type { CustomDateRange } from '@/shared/types/dateRange';
import { RangeSelector } from '../RangeSelector';
import '@/shared/i18n';

const applied = vi.fn<(range: CustomDateRange) => void>();

const Harness = ({ initial }: { initial: CustomDateRange | null }) => {
  const [value, setValue] = useState<TimeRange>('custom');
  const [customRange, setCustomRange] = useState(initial);
  return (
    <RangeSelector
      value={value}
      onChange={setValue}
      customRange={customRange}
      onCustomRangeChange={(range) => {
        applied(range);
        setCustomRange(range);
      }}
    />
  );
};

const openPicker = () => fireEvent.click(screen.getByRole('combobox', { name: 'Time range' }));
const inputValue = (label: string) => screen.getByLabelText<HTMLInputElement>(label).value;
const apply = () => fireEvent.click(screen.getByRole('button', { name: 'Apply' }));

describe.each(['UTC', 'Europe/Paris', 'Pacific/Kiritimati', 'America/Los_Angeles'])(
  'RangeSelector in %s',
  (zone) => {
    beforeEach(() => {
      vi.stubEnv('TZ', zone);
      applied.mockReset();
    });

    afterEach(() => {
      vi.useRealTimers();
      vi.unstubAllEnvs();
    });

    it('shows the applied days and applying again changes nothing', () => {
      const range = {
        from: new Date(2026, 2, 29, 0, 0, 0, 0),
        to: new Date(2026, 9, 25, 23, 59, 59, 999),
      };
      render(<Harness initial={range} />);

      for (let pass = 0; pass < 2; pass += 1) {
        openPicker();
        expect(inputValue('From')).toBe('2026-03-29');
        expect(inputValue('To')).toBe('2026-10-25');
        apply();
        expect(applied).toHaveBeenLastCalledWith(range);
      }
      expect(applied).toHaveBeenCalledTimes(2);
    });

    it.each([
      ['just after', 0, 0],
      ['just before', 23, 59],
    ])('defaults to the last 7 local days %s midnight', (_, hours, minutes) => {
      vi.useFakeTimers({ toFake: ['Date'] });
      vi.setSystemTime(new Date(2026, 5, 15, hours, minutes, 30));
      render(<Harness initial={null} />);
      openPicker();

      expect(inputValue('From')).toBe('2026-06-08');
      expect(inputValue('To')).toBe('2026-06-15');
    });
  },
);
