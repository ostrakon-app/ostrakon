import { CalendarRange } from 'lucide-react';
import React, { useState } from 'react';
import { useTranslation } from 'react-i18next';
import { TimeRange, TIME_RANGE_GROUPS } from '@/shared/constants/config';
import { CustomDateRange, formatDateForInput, parseDateFromInput } from '@/shared/types/dateRange';
import { Select, SelectOptionGroup } from './Select';

const DAY_MS = 86_400_000;
const DEFAULT_CUSTOM_DAYS = 7;

const INPUT_CLASS =
  'border-border bg-surface-hover text-text-primary focus-visible:ring-primary w-full rounded-md border px-2.5 py-1.5 text-sm focus-visible:ring-2 focus-visible:outline-none';

interface RangeSelectorProps {
  value: TimeRange;
  onChange: (range: TimeRange) => void;
  customRange?: CustomDateRange | null;
  onCustomRangeChange?: (range: CustomDateRange) => void;
}

export const RangeSelector: React.FC<RangeSelectorProps> = ({
  value,
  onChange,
  customRange,
  onCustomRangeChange,
}) => {
  const { t, i18n } = useTranslation('common');
  const [from, setFrom] = useState(() =>
    customRange
      ? formatDateForInput(customRange.from)
      : formatDateForInput(new Date(Date.now() - DEFAULT_CUSTOM_DAYS * DAY_MS)),
  );
  const [to, setTo] = useState(() =>
    customRange ? formatDateForInput(customRange.to) : formatDateForInput(new Date()),
  );
  const [pickingCustom, setPickingCustom] = useState(false);
  const [pickerEpoch, setPickerEpoch] = useState(0);

  // Re-seed the inputs when the applied custom range changes externally.
  const [previousCustomRange, setPreviousCustomRange] = useState(customRange);
  if (customRange !== previousCustomRange) {
    setPreviousCustomRange(customRange);
    if (customRange) {
      setFrom(formatDateForInput(customRange.from));
      setTo(formatDateForInput(customRange.to));
    }
  }

  // Drop the draft as soon as a preset is selected again.
  const [previousValue, setPreviousValue] = useState(value);
  if (value !== previousValue) {
    setPreviousValue(value);
    if (value !== 'custom') setPickingCustom(false);
  }

  const rangeOptions: SelectOptionGroup[] = [
    {
      label: t('chartControls.groups.short'),
      options: TIME_RANGE_GROUPS.short.map((range) => ({ value: range, label: range })),
    },
    {
      label: t('chartControls.groups.medium'),
      options: TIME_RANGE_GROUPS.medium.map((range) => ({ value: range, label: range })),
    },
    {
      label: t('chartControls.groups.long'),
      options: TIME_RANGE_GROUPS.long.map((range) => ({ value: range, label: range })),
    },
  ];

  const formatDay = (date: Date) =>
    new Intl.DateTimeFormat(i18n.language, { day: '2-digit', month: 'short' }).format(date);

  const customLabel = customRange
    ? `${formatDay(customRange.from)} - ${formatDay(customRange.to)}`
    : t('chartControls.custom');

  const showPicker = value === 'custom' || pickingCustom;

  const handleApply = () => {
    if (!from || !to) return;
    const fromDate = parseDateFromInput(from);
    const toDate = parseDateFromInput(to);
    toDate.setHours(23, 59, 59, 999);
    if (fromDate <= toDate) {
      onCustomRangeChange?.({ from: fromDate, to: toDate });
      onChange('custom');
      setPickingCustom(false);
      setPickerEpoch((epoch) => epoch + 1);
    }
  };

  const footer = onCustomRangeChange ? (
    showPicker ? (
      <div className="space-y-2 p-3">
        <label className="flex flex-col gap-1">
          <span className="text-text-secondary text-xs">{t('chartControls.customFrom')}</span>
          <input
            type="date"
            value={from}
            onChange={(event) => setFrom(event.target.value)}
            className={INPUT_CLASS}
          />
        </label>
        <label className="flex flex-col gap-1">
          <span className="text-text-secondary text-xs">{t('chartControls.customTo')}</span>
          <input
            type="date"
            value={to}
            onChange={(event) => setTo(event.target.value)}
            className={INPUT_CLASS}
          />
        </label>
        <button
          type="button"
          onClick={handleApply}
          disabled={!from || !to}
          className="bg-primary text-primary-fg w-full rounded-md px-3 py-2 text-sm font-medium disabled:cursor-not-allowed disabled:opacity-50"
        >
          {t('chartControls.customApply')}
        </button>
      </div>
    ) : (
      <button
        type="button"
        onClick={() => setPickingCustom(true)}
        className="text-text-secondary hover:bg-surface-hover hover:text-text-primary flex w-full items-center gap-2 px-3 py-2 text-sm"
      >
        <CalendarRange className="size-4" />
        {t('chartControls.custom')}
      </button>
    )
  ) : undefined;

  return (
    <Select
      key={pickerEpoch}
      value={value === 'custom' ? '' : value}
      onChange={(selected) => onChange(selected as TimeRange)}
      options={rangeOptions}
      aria-label={t('chartControls.range')}
      size="sm"
      placeholder={value === 'custom' ? customLabel : undefined}
      footer={footer}
    />
  );
};
