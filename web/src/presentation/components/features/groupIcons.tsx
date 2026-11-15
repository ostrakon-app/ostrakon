import { Folder } from 'lucide-react';
import React from 'react';
import { GROUP_ICONS } from '../../../shared/constants/config';
import type { IconOption } from '../ui/IconPicker';

/** Icon picker options with labels resolved through the `triggers` namespace. */
export const groupIconOptions = (translate: (key: string) => string): IconOption[] =>
  GROUP_ICONS.map((entry) => ({
    ...entry,
    label: translate(`groups.icons.${entry.value}`),
  }));

/** Rendered icon for a stored group icon slug, falling back to a folder. */
export const groupIconNode = (icon: string | null): React.ReactNode =>
  GROUP_ICONS.find((entry) => entry.value === icon)?.icon ?? <Folder className="size-4" />;
