import { create } from 'zustand';
import { persist } from 'zustand/middleware';

export type DateFormat = 'relative' | 'absolute' | 'iso';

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
      name: 'bc-date-format',
      partialize: (state) => ({ dateFormat: state.dateFormat }),
    }
  )
);
