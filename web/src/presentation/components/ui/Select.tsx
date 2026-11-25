import { ChevronDown } from 'lucide-react';
import React, {
  useCallback,
  useEffect,
  useId,
  useLayoutEffect,
  useMemo,
  useRef,
  useState,
} from 'react';

export interface SelectOption {
  value: string;
  label: string;
  disabled?: boolean;
}

export interface SelectOptionGroup {
  label: string;
  options: readonly SelectOption[];
}

type SelectOptions = readonly SelectOption[] | readonly SelectOptionGroup[];

interface SelectProps {
  value: string;
  onChange: (value: string) => void;
  options: SelectOptions;
  'aria-label': string;
  size?: 'sm' | 'md';
  placeholder?: string;
  footer?: React.ReactNode | ((close: () => void) => React.ReactNode);
  disabled?: boolean;
  className?: string;
  leading?: React.ReactNode;
}

interface FlatOption extends SelectOption {
  groupLabel?: string;
}

function isGrouped(options: SelectOptions): options is readonly SelectOptionGroup[] {
  return options.length > 0 && 'options' in options[0];
}

function flatten(options: SelectOptions): FlatOption[] {
  if (isGrouped(options)) {
    return options.flatMap((group) =>
      group.options.map((option) => ({ ...option, groupLabel: group.label })),
    );
  }
  return options.map((option) => ({ ...option }));
}

const TRIGGER_SIZES = {
  sm: 'px-2.5 py-1.5 text-xs',
  md: 'px-3 py-1.5 text-sm',
} as const;

export const Select: React.FC<SelectProps> = ({
  value,
  onChange,
  options,
  'aria-label': ariaLabel,
  size = 'md',
  placeholder,
  footer,
  disabled = false,
  className = '',
  leading,
}) => {
  const baseId = useId();
  const rootRef = useRef<HTMLDivElement>(null);
  const triggerRef = useRef<HTMLButtonElement>(null);
  const popoverRef = useRef<HTMLDivElement>(null);
  const [isOpen, setIsOpen] = useState(false);
  const [activeIndex, setActiveIndex] = useState(0);
  const [placement, setPlacement] = useState({ dropUp: false, left: 0 });
  const typeaheadRef = useRef({ search: '', lastTime: 0 });

  const flat = useMemo(() => flatten(options), [options]);
  const enabledIndices = useMemo(
    () => flat.flatMap((option, index) => (option.disabled ? [] : [index])),
    [flat],
  );
  const groups = useMemo(() => {
    const result: {
      id: string;
      label?: string;
      items: { option: FlatOption; index: number }[];
    }[] = [];
    let current: (typeof result)[number] | null = null;
    flat.forEach((option, index) => {
      if (!current || current.label !== option.groupLabel) {
        current = { id: `${baseId}-group-${result.length}`, label: option.groupLabel, items: [] };
        result.push(current);
      }
      current.items.push({ option, index });
    });
    return result;
  }, [flat, baseId]);
  const selectedIndex = flat.findIndex((option) => option.value === value);

  const initialActiveIndex = () => {
    if (selectedIndex >= 0 && !flat[selectedIndex]?.disabled) return selectedIndex;
    return enabledIndices[0] ?? 0;
  };

  const openList = () => {
    if (disabled || flat.length === 0) return;
    typeaheadRef.current = { search: '', lastTime: 0 };
    setActiveIndex(initialActiveIndex());
    setIsOpen(true);
  };

  const toggle = () => {
    if (isOpen) {
      setIsOpen(false);
    } else {
      openList();
    }
  };

  const close = (restoreFocus = true) => {
    setIsOpen(false);
    if (restoreFocus) triggerRef.current?.focus();
  };

  // Footer slots may need to close the popover without restoring focus (the
  // follow-up action, e.g. opening a modal, takes focus instead).
  const closePopover = useCallback(() => setIsOpen(false), []);

  const selectIndex = (index: number) => {
    const option = flat[index];
    if (!option || option.disabled) return;
    onChange(option.value);
    close();
  };

  const moveActive = (direction: 1 | -1) => {
    const position = enabledIndices.indexOf(activeIndex);
    if (position === -1) return;
    const nextPosition = position + direction;
    if (nextPosition < 0 || nextPosition >= enabledIndices.length) return;
    setActiveIndex(enabledIndices[nextPosition]);
  };

  const typeahead = (character: string) => {
    const now = Date.now();
    const buffer = now - typeaheadRef.current.lastTime < 500 ? typeaheadRef.current.search : '';
    const search = (buffer + character).toLowerCase();
    typeaheadRef.current.search = search;
    typeaheadRef.current.lastTime = now;

    const startPosition = enabledIndices.indexOf(activeIndex);
    const ordered = [
      ...enabledIndices.slice(startPosition + 1),
      ...enabledIndices.slice(0, startPosition + 1),
    ];
    const match = ordered.find((index) =>
      (flat[index]?.label ?? '').toLowerCase().startsWith(search),
    );
    if (match !== undefined) setActiveIndex(match);
  };

  const handleTriggerKeyDown = (event: React.KeyboardEvent<HTMLButtonElement>) => {
    switch (event.key) {
      case 'Enter':
      case ' ':
        event.preventDefault();
        if (isOpen) {
          selectIndex(activeIndex);
        } else {
          openList();
        }
        break;
      case 'ArrowDown':
        event.preventDefault();
        if (isOpen) {
          moveActive(1);
        } else {
          openList();
        }
        break;
      case 'ArrowUp':
        if (isOpen) {
          event.preventDefault();
          moveActive(-1);
        }
        break;
      case 'Home':
      case 'End':
        if (isOpen && enabledIndices.length > 0) {
          event.preventDefault();
          setActiveIndex(
            event.key === 'Home' ? enabledIndices[0] : enabledIndices[enabledIndices.length - 1],
          );
        }
        break;
      case 'Escape':
        if (isOpen) {
          event.preventDefault();
          close();
        }
        break;
      case 'Tab':
        if (isOpen) setIsOpen(false);
        break;
      default:
        if (isOpen && event.key.length === 1) {
          event.preventDefault();
          typeahead(event.key);
        }
        break;
    }
  };

  useEffect(() => {
    if (!isOpen) return;
    const handleClickOutside = (event: MouseEvent) => {
      if (rootRef.current && !rootRef.current.contains(event.target as Node)) {
        setIsOpen(false);
      }
    };
    document.addEventListener('mousedown', handleClickOutside);
    return () => document.removeEventListener('mousedown', handleClickOutside);
  }, [isOpen]);

  const measurePlacement = useCallback(() => {
    const trigger = triggerRef.current;
    const popover = popoverRef.current;
    if (!trigger || !popover) return;

    const triggerRect = trigger.getBoundingClientRect();
    const popoverRect = popover.getBoundingClientRect();
    const viewportWidth = window.innerWidth;
    const margin = 16;
    const spaceBelow = window.innerHeight - triggerRect.bottom;
    const spaceAbove = triggerRect.top;

    let left = triggerRect.left;
    if (left + popoverRect.width > viewportWidth - margin) {
      left = triggerRect.right - popoverRect.width;
    }
    left = Math.max(margin, Math.min(left, viewportWidth - margin - popoverRect.width));

    setPlacement({
      dropUp: spaceBelow < popoverRect.height && spaceAbove > spaceBelow,
      left: left - triggerRect.left,
    });
  }, []);

  useLayoutEffect(() => {
    if (!isOpen) return;
    measurePlacement();
  }, [isOpen, measurePlacement]);

  useEffect(() => {
    if (!isOpen) return;
    const handleViewportChange = () => measurePlacement();
    window.addEventListener('resize', handleViewportChange);
    window.addEventListener('scroll', handleViewportChange, true);
    return () => {
      window.removeEventListener('resize', handleViewportChange);
      window.removeEventListener('scroll', handleViewportChange, true);
    };
  }, [isOpen, measurePlacement]);

  useLayoutEffect(() => {
    if (!isOpen) return;
    document
      .getElementById(`${baseId}-option-${activeIndex}`)
      ?.scrollIntoView?.({ block: 'nearest' });
  }, [isOpen, activeIndex, baseId]);

  const listboxId = `${baseId}-listbox`;
  const activeDescendant =
    isOpen && enabledIndices.length > 0 ? `${baseId}-option-${activeIndex}` : undefined;
  const selectedLabel = selectedIndex >= 0 ? flat[selectedIndex].label : undefined;

  return (
    <div ref={rootRef} className={`relative inline-block ${className}`}>
      <button
        ref={triggerRef}
        type="button"
        role="combobox"
        aria-haspopup="listbox"
        aria-expanded={isOpen}
        aria-controls={listboxId}
        aria-activedescendant={activeDescendant}
        aria-label={ariaLabel}
        disabled={disabled}
        onClick={toggle}
        onKeyDown={handleTriggerKeyDown}
        className={`border-border bg-surface-hover text-text-primary hover:bg-surface focus-visible:ring-primary inline-flex w-full items-center justify-between gap-2 rounded-md border font-medium transition-colors focus-visible:ring-2 focus-visible:outline-none ${TRIGGER_SIZES[size]} ${
          disabled ? 'cursor-not-allowed opacity-50' : ''
        }`}
      >
        <span className="flex min-w-0 flex-1 items-center gap-2">
          {leading}
          <span className={`truncate ${selectedLabel ? '' : 'text-text-secondary'}`}>
            {selectedLabel ?? placeholder ?? ''}
          </span>
        </span>
        <ChevronDown
          aria-hidden="true"
          className={`text-text-secondary size-4 shrink-0 transition-transform ${isOpen ? 'rotate-180' : ''}`}
        />
      </button>

      {isOpen && (
        <div
          ref={popoverRef}
          style={{ left: placement.left }}
          className={`border-border bg-surface absolute z-50 max-h-80 w-max max-w-[calc(100vw-2rem)] min-w-full overflow-hidden rounded-xl border ${
            placement.dropUp ? 'bottom-full mb-1' : 'top-full mt-1'
          }`}
        >
          <div
            role="listbox"
            id={listboxId}
            aria-label={ariaLabel}
            className="max-h-64 overflow-y-auto py-1"
          >
            {groups.map((group) => {
              const optionNodes = group.items.map(({ option, index }) => {
                const selected = option.value === value;
                const active = index === activeIndex;

                let optionClass =
                  'flex w-full items-center gap-2 px-3 py-2 text-sm transition-colors';
                if (option.disabled) {
                  optionClass += ' cursor-not-allowed text-text-muted opacity-50';
                } else if (selected) {
                  optionClass += ' bg-primary text-primary-fg';
                } else if (active) {
                  optionClass += ' bg-surface-hover text-text-primary';
                } else {
                  optionClass += ' cursor-pointer text-text-secondary';
                }

                return (
                  <div
                    key={`${baseId}-option-${index}`}
                    role="option"
                    id={`${baseId}-option-${index}`}
                    aria-selected={selected}
                    aria-disabled={option.disabled || undefined}
                    onClick={() => selectIndex(index)}
                    className={optionClass}
                  >
                    {option.label}
                  </div>
                );
              });

              if (!group.label) {
                return <React.Fragment key={group.id}>{optionNodes}</React.Fragment>;
              }

              return (
                <div key={group.id} role="group" aria-labelledby={group.id}>
                  <div
                    id={group.id}
                    className="text-text-secondary px-3 py-1 text-xs font-medium tracking-widest uppercase"
                  >
                    {group.label}
                  </div>
                  {optionNodes}
                </div>
              );
            })}
          </div>
          {footer && (
            <div className="border-border border-t">
              {typeof footer === 'function' ? footer(closePopover) : footer}
            </div>
          )}
        </div>
      )}
    </div>
  );
};
