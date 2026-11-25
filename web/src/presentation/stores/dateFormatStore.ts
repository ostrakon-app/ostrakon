import { create } from 'zustand';
import { persist } from 'zustand/middleware';
import { migrateLegacyStorageKey } from '@/shared/utils/migrateStorageKey';

export type DateFormat = 'relative' | 'absolute' | 'iso';

const DATE_FORMAT_KEY = 'os-date-format';
migrateLegacyStorageKey('bc-date-format', DATE_FORMAT_KEY);

interface DateFormatState {
  dateFormat: DateFormat;
  setDateFormat: (format: DateFormat) => void;
}

export const useDateFormatStore = create<DateFormatState>()(
  persist(
    (set) => ({
      dateFormat: 'relative',

      setDateFormat: (format: DateFormat) => {
        set({ dateFormat: format });
      },
    }),
    {
      name: DATE_FORMAT_KEY,
      partialize: (state) => ({ dateFormat: state.dateFormat }),
    }
  )
);
