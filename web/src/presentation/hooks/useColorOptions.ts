import { useMemo } from 'react';
import { useTranslation } from 'react-i18next';
import { AVAILABLE_COLORS } from '@/shared/constants/config';
import type { ColorOption } from '../components/ui/ColorPicker';

/** Picker options with the translated name of each swatch (`common:colorPicker.colors.*`). */
export const useColorOptions = (): ColorOption[] => {
  const { t } = useTranslation('common');
  return useMemo(
    () =>
      AVAILABLE_COLORS.map((option) => ({
        value: option.hex,
        label: t(`colorPicker.colors.${option.name}`),
        hex: option.hex,
      })),
    [t],
  );
};
