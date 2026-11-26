import { Check, ChevronDown, ChevronRight, Search } from 'lucide-react';
import React, { useId, useLayoutEffect, useRef, useState } from 'react';
import { useTranslation } from 'react-i18next';
import {
  COUNTRY_DIMENSION,
  type ExploreKey,
  type ExploreKeyGroup,
} from '@/presentation/pages/triggers/exploreData';

interface KeyComboboxProps {
  /** Every selectable key, already ranked (`rankExploreKeys`). */
  keys: ExploreKey[];
  /** Selected key; null selects the "none" entry when `noneLabel` is set. */
  value: string | null;
  onChange: (key: string | null) => void;
  /** Visible name of the control (Show, Cross with): prefixes the accessible name. */
  label: string;
  /** Display name of a key (translated for the derived ones, the raw key otherwise). */
  keyLabel: (key: string) => string;
  /** Reason shown on a key that cannot be picked, by key. */
  disabled?: Record<string, string>;
  /** Adds an entry that clears the selection (breakdown only). */
  noneLabel?: string;
  /** Events the stats were computed on: coverage is a share of this sample, not a global figure. */
  sampleSize?: number;
}

const NONE_ID = '\u0000none';
const MAIN_GROUPS: Exclude<ExploreKeyGroup, 'technical'>[] = ['time', 'attribute', 'number'];

const isDerived = (key: ExploreKey): boolean =>
  key.group === 'time' || key.key === COUNTRY_DIMENSION;

interface Item {
  id: string;
  key: string | null;
  group: ExploreKeyGroup | 'none';
  data?: ExploreKey;
}

export const KeyCombobox: React.FC<KeyComboboxProps> = ({
  keys,
  value,
  onChange,
  label,
  keyLabel,
  disabled = {},
  noneLabel,
  sampleSize,
}) => {
  const { t } = useTranslation('triggers');
  const baseId = useId();
  const rootRef = useRef<HTMLDivElement>(null);
  const triggerRef = useRef<HTMLButtonElement>(null);
  const inputRef = useRef<HTMLInputElement>(null);
  const [isOpen, setIsOpen] = useState(false);
  const [query, setQuery] = useState('');
  const [techExpanded, setTechExpanded] = useState(false);
  const [activeId, setActiveId] = useState<string | null>(null);

  const needle = query.trim().toLowerCase();
  const matches = (key: ExploreKey): boolean =>
    !needle ||
    key.key.toLowerCase().includes(needle) ||
    keyLabel(key.key).toLowerCase().includes(needle);

  const technicalKeys = keys.filter((key) => key.group === 'technical');
  const technicalMatches = technicalKeys.filter(matches);
  // A search that lands in the technical keys opens them without a click.
  const techOpen = techExpanded || (needle !== '' && technicalMatches.length > 0);

  const sections = MAIN_GROUPS.map((group) => ({
    group,
    rows: keys.filter((key) => key.group === group && matches(key)),
  })).filter((section) => section.rows.length > 0);

  const toItem = (data: ExploreKey): Item => ({
    id: data.key,
    key: data.key,
    group: data.group,
    data,
  });
  const items: Item[] = [
    ...(noneLabel && !needle ? [{ id: NONE_ID, key: null, group: 'none' as const }] : []),
    ...sections.flatMap((section) => section.rows.map(toItem)),
    ...(techOpen ? technicalMatches.map(toItem) : []),
  ];

  const foundIndex = items.findIndex((item) => item.id === activeId);
  const activeIndex = foundIndex >= 0 ? foundIndex : 0;
  const activeItem: Item | undefined = items[activeIndex];
  const optionId = (index: number): string => `${baseId}-option-${index}`;

  const close = (restoreFocus: boolean) => {
    setIsOpen(false);
    if (restoreFocus) triggerRef.current?.focus();
  };

  const openList = () => {
    const current = keys.find((key) => key.key === value);
    setQuery('');
    setTechExpanded(current?.group === 'technical');
    setActiveId(value ?? (noneLabel ? NONE_ID : null));
    setIsOpen(true);
  };

  useLayoutEffect(() => {
    if (!isOpen) return;
    inputRef.current?.focus();
  }, [isOpen]);

  useLayoutEffect(() => {
    if (!isOpen) return;
    document.getElementById(optionId(activeIndex))?.scrollIntoView?.({ block: 'nearest' });
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [isOpen, activeIndex]);

  const select = (item: Item | undefined) => {
    if (!item || (item.key !== null && disabled[item.key])) return;
    onChange(item.key);
    close(true);
  };

  const move = (index: number) => {
    const next = items[Math.max(0, Math.min(items.length - 1, index))];
    if (next) setActiveId(next.id);
  };

  const handleKeyDown = (event: React.KeyboardEvent<HTMLDivElement>) => {
    const onInput = event.target === inputRef.current;
    switch (event.key) {
      case 'ArrowDown':
        event.preventDefault();
        move(activeIndex + 1);
        break;
      case 'ArrowUp':
        event.preventDefault();
        move(activeIndex - 1);
        break;
      case 'Home':
        event.preventDefault();
        move(0);
        break;
      case 'End':
        event.preventDefault();
        move(items.length - 1);
        break;
      case 'Enter':
        if (onInput) {
          event.preventDefault();
          select(activeItem);
        }
        break;
      case 'Escape':
        event.preventDefault();
        close(true);
        break;
      default:
        break;
    }
  };

  // Focus leaving the control (Tab, click elsewhere) closes it: no keyboard trap.
  const handleBlur = (event: React.FocusEvent<HTMLDivElement>) => {
    if (!rootRef.current?.contains(event.relatedTarget as Node | null)) setIsOpen(false);
  };

  const triggerText = value === null ? (noneLabel ?? '') : keyLabel(value);
  const selectedKey = keys.find((key) => key.key === value);
  const mono = value !== null && !(selectedKey && isDerived(selectedKey));

  const coverageText = (percent: number): string =>
    sampleSize === undefined
      ? t('explore.keys.coverageSample', { percent })
      : t('explore.keys.coverage', { percent, count: sampleSize });

  const renderStats = (key: ExploreKey, id: string) => {
    if (key.group === 'time' || key.key === COUNTRY_DIMENSION) return null;
    const percent = key.coverage === undefined ? null : Math.round(key.coverage * 100);
    const values =
      key.distinct === undefined
        ? null
        : key.distinctCapped
          ? t('explore.keys.valuesCapped', { count: key.distinct })
          : t('explore.keys.values', { count: key.distinct });
    if (percent === null && values === null) return null;
    return (
      <span id={id} className="flex shrink-0 items-center gap-2 font-mono text-xs text-text-secondary">
        {values !== null && <span className="whitespace-nowrap">{values}</span>}
        {percent !== null && key.group !== 'technical' && (
          <span
            className="flex w-18 items-center justify-end gap-1.5"
            title={coverageText(percent)}
          >
            <span className="sr-only">{coverageText(percent)}</span>
            <span aria-hidden="true" className="h-1 w-7 overflow-hidden rounded-full bg-border">
              <span
                className="block h-full bg-text-secondary"
                style={{ width: `${percent}%` }}
              />
            </span>
            <span aria-hidden="true" className="min-w-8 text-right">{`${percent}%`}</span>
          </span>
        )}
      </span>
    );
  };

  const renderOption = (item: Item) => {
    const index = items.indexOf(item);
    const selected = item.key === value;
    const reason = item.key !== null ? disabled[item.key] : undefined;
    const nameId = `${optionId(index)}-name`;
    const reasonId = `${optionId(index)}-reason`;
    const statsId = `${optionId(index)}-stats`;
    const data = item.data;
    const stats = data ? renderStats(data, statsId) : null;
    const describedBy = [reason ? reasonId : null, stats ? statsId : null].filter(Boolean).join(' ');
    const derived = !data || isDerived(data);

    let nameClass = derived ? 'text-base font-medium' : 'font-mono text-sm';
    if (reason) nameClass += ' text-text-muted';
    else if (data?.group === 'number' || data?.group === 'technical') nameClass += ' text-text-secondary';
    else nameClass += ' text-text-primary';

    let rowClass = 'flex w-full items-center gap-2.5 rounded-sm px-2 py-1.5 text-left transition-colors';
    if (reason) rowClass += ' cursor-not-allowed';
    else rowClass += ' cursor-pointer';
    if (index === activeIndex) rowClass += ' bg-surface-hover';
    else if (selected) rowClass += ' bg-primary/10';

    return (
      <div
        key={item.id}
        id={optionId(index)}
        role="option"
        aria-selected={selected}
        aria-disabled={reason ? true : undefined}
        aria-labelledby={nameId}
        aria-describedby={describedBy || undefined}
        onClick={() => select(item)}
        onMouseMove={() => setActiveId(item.id)}
        className={rowClass}
      >
        <span className="flex min-w-0 flex-1 flex-col">
          <span id={nameId} className={`truncate ${nameClass}`}>
            {item.key === null ? noneLabel : keyLabel(item.key)}
          </span>
          {reason && (
            <span id={reasonId} className="text-xs text-text-secondary">
              {reason}
            </span>
          )}
        </span>
        {stats}
        {selected && <Check aria-hidden="true" className="size-3.5 shrink-0 text-primary-text" />}
      </div>
    );
  };

  const noneItem = items.find((item) => item.group === 'none');
  const itemOf = (key: ExploreKey): Item => items.find((item) => item.id === key.key) as Item;
  const hint = (group: ExploreKeyGroup): string | null =>
    group === 'time' ? null : t(`explore.keys.hints.${group}`);

  const triggerClass = `inline-flex min-h-7 items-center gap-1.5 rounded-md border py-1 pr-2 pl-2.5 text-sm outline-none transition-colors focus-visible:ring-2 focus-visible:ring-primary ${
    value === null
      ? 'border-border text-text-secondary hover:border-border-strong hover:text-text-primary'
      : 'border-primary bg-primary/10 text-primary-text'
  } ${mono ? 'font-mono' : 'font-medium'}`;

  const listboxId = `${baseId}-listbox`;
  const technicalId = `${baseId}-technical`;
  const noMatch = items.length === 0;

  return (
    <div ref={rootRef} className="relative inline-block" onBlur={handleBlur}>
      <button
        ref={triggerRef}
        type="button"
        aria-haspopup="listbox"
        aria-expanded={isOpen}
        aria-label={`${label}: ${triggerText}`}
        onClick={() => (isOpen ? close(false) : openList())}
        onKeyDown={(event) => {
          if (event.key === 'ArrowDown' && !isOpen) {
            event.preventDefault();
            openList();
          }
        }}
        className={triggerClass}
      >
        <span>{triggerText}</span>
        <ChevronDown aria-hidden="true" className="size-3 text-text-secondary" />
      </button>

      {isOpen && (
        <div
          onKeyDown={handleKeyDown}
          onMouseDown={(event) => {
            if (event.target !== inputRef.current) event.preventDefault();
          }}
          className="fixed inset-x-2 bottom-2 z-30 flex flex-col rounded-xl border border-border-strong bg-surface-elevated sm:absolute sm:inset-x-auto sm:top-full sm:bottom-auto sm:left-0 sm:mt-1 sm:w-80 sm:max-w-[calc(100vw-2rem)]"
        >
          <div className="flex items-center gap-2 border-b border-border px-2.5 py-2">
            <Search aria-hidden="true" className="size-3.5 shrink-0 text-text-secondary" />
            <input
              ref={inputRef}
              type="text"
              role="combobox"
              aria-expanded
              aria-controls={listboxId}
              aria-activedescendant={activeItem ? optionId(activeIndex) : undefined}
              aria-autocomplete="list"
              aria-label={t('explore.keys.search')}
              placeholder={t('explore.keys.searchPlaceholder', { count: keys.length })}
              value={query}
              onChange={(event) => {
                setQuery(event.target.value);
                setActiveId(null);
              }}
              className="h-7 min-w-0 flex-1 rounded-sm bg-transparent text-base text-text-primary outline-none placeholder:text-text-secondary focus-visible:ring-2 focus-visible:ring-primary"
            />
            <kbd className="rounded-sm border border-border px-1.5 font-mono text-xs text-text-secondary">
              {t('explore.keys.escape')}
            </kbd>
          </div>

          <div
            role="listbox"
            id={listboxId}
            aria-label={label}
            className="flex max-h-[50vh] flex-col overflow-y-auto px-1 pt-1 pb-1.5 sm:max-h-72"
          >
            {noneItem && renderOption(noneItem)}
            {sections.map((section) => {
              const headerId = `${baseId}-group-${section.group}`;
              return (
                <div key={section.group} role="group" aria-labelledby={headerId}>
                  <div className="flex items-baseline gap-2 px-2 pt-2.5 pb-1">
                    <span
                      id={headerId}
                      className="text-xs font-medium tracking-widest text-text-secondary uppercase"
                    >
                      {t(`explore.keys.groups.${section.group}`)}
                    </span>
                    {hint(section.group) && (
                      <span className="flex-1 text-right text-xs text-text-secondary">
                        {hint(section.group)}
                      </span>
                    )}
                  </div>
                  {section.rows.map((key) => renderOption(itemOf(key)))}
                </div>
              );
            })}
            {technicalMatches.length > 0 && (
              <div role="presentation" className="mt-1.5 border-t border-border">
                <button
                  type="button"
                  aria-expanded={techOpen}
                  aria-controls={technicalId}
                  onClick={() => {
                    setTechExpanded(!techOpen);
                    inputRef.current?.focus();
                  }}
                  className="flex w-full items-center gap-1.5 rounded-sm p-2 text-left text-xs font-medium tracking-widest text-text-secondary uppercase outline-none hover:text-text-primary focus-visible:ring-2 focus-visible:ring-primary"
                >
                  {techOpen ? (
                    <ChevronDown aria-hidden="true" className="size-3" />
                  ) : (
                    <ChevronRight aria-hidden="true" className="size-3" />
                  )}
                  {t('explore.keys.technicalToggle', { count: technicalMatches.length })}
                  <span className="flex-1 text-right font-normal tracking-normal normal-case">
                    {t('explore.keys.hints.technical')}
                  </span>
                </button>
              </div>
            )}
            {technicalMatches.length > 0 && (
              <div
                id={technicalId}
                role="group"
                aria-label={t('explore.keys.groups.technical')}
                hidden={!techOpen}
              >
                {techOpen && technicalMatches.map((key) => renderOption(itemOf(key)))}
              </div>
            )}
          </div>

          {sampleSize !== undefined && sampleSize > 0 && (
            <p className="border-t border-border px-2.5 py-1.5 text-xs text-text-secondary">
              {t('explore.keys.sampleNote', { count: sampleSize })}
            </p>
          )}

          {noMatch && (
            <p role="status" className="px-2 py-4 text-center text-sm text-text-secondary">
              {t('explore.keys.noMatch', { query: query.trim() })}
            </p>
          )}
        </div>
      )}
    </div>
  );
};
