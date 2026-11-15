import React, { useRef } from 'react';

export interface SegmentedOption {
  value: string;
  label: React.ReactNode;
  disabled?: boolean;
}

interface SegmentedControlProps {
  options: readonly SegmentedOption[];
  value: string;
  onChange: (value: string) => void;
  'aria-label': string;
  className?: string;
}

export const SegmentedControl: React.FC<SegmentedControlProps> = ({
  options,
  value,
  onChange,
  'aria-label': ariaLabel,
  className = '',
}) => {
  const refs = useRef<(HTMLButtonElement | null)[]>([]);
  const enabled = options.map((option) => !option.disabled);
  const selectedIndex = Math.max(
    0,
    options.findIndex((option) => option.value === value),
  );
  const focusableIndex = enabled[selectedIndex] ? selectedIndex : enabled.findIndex(Boolean);

  const move = (fromIndex: number, direction: 1 | -1): number => {
    let next = fromIndex;
    for (let step = 0; step < options.length; step += 1) {
      next = (next + direction + options.length) % options.length;
      if (enabled[next]) return next;
    }
    return fromIndex;
  };

  const handleKeyDown = (event: React.KeyboardEvent<HTMLButtonElement>, index: number) => {
    let next = -1;
    if (event.key === 'ArrowRight' || event.key === 'ArrowDown') {
      next = move(index, 1);
    } else if (event.key === 'ArrowLeft' || event.key === 'ArrowUp') {
      next = move(index, -1);
    } else if (event.key === 'Home') {
      next = enabled.findIndex(Boolean);
    } else if (event.key === 'End') {
      next = enabled.lastIndexOf(true);
    }

    if (next >= 0) {
      event.preventDefault();
      onChange(options[next].value);
      refs.current[next]?.focus();
    }
  };

  return (
    <div
      role="radiogroup"
      aria-label={ariaLabel}
      className={`border-border bg-background flex gap-0.5 rounded-md border p-0.5 ${className}`}
    >
      {options.map((option, index) => {
        const selected = option.value === value;
        return (
          <button
            key={option.value}
            ref={(element) => {
              refs.current[index] = element;
            }}
            type="button"
            role="radio"
            aria-checked={selected}
            disabled={option.disabled}
            tabIndex={index === focusableIndex ? 0 : -1}
            onClick={() => {
              if (option.disabled) return;
              onChange(option.value);
            }}
            onKeyDown={(event) => handleKeyDown(event, index)}
            className={`focus-visible:ring-primary inline-flex min-h-6 items-center rounded-sm px-2 py-0.5 text-sm font-medium transition-colors focus-visible:ring-2 focus-visible:outline-none disabled:cursor-not-allowed disabled:opacity-50 ${
              selected
                ? 'bg-primary text-primary-fg'
                : 'text-text-secondary hover:text-text-primary'
            }`}
          >
            {option.label}
          </button>
        );
      })}
    </div>
  );
};
