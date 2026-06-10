import { ListFilter, ChevronDown, ChevronUp, X, ArrowLeft } from 'lucide-react';
import React, { useState, useRef, useEffect } from 'react';
import { useTranslation } from 'react-i18next';
import { MetadataFieldType, MetadataFilters } from '../../../domain/entities/Event';

interface MetadataFilterSelectorProps {
  fields: Record<string, MetadataFieldType>;
  filters: MetadataFilters;
  onChange: (filters: MetadataFilters) => void;
  isLoading?: boolean;
}

export const MetadataFilterSelector: React.FC<MetadataFilterSelectorProps> = ({
  fields,
  filters,
  onChange,
  isLoading = false,
}) => {
  const { t } = useTranslation('triggers');
  const [isOpen, setIsOpen] = useState(false);
  const [selectedField, setSelectedField] = useState<string | null>(null);
  const [inputValue, setInputValue] = useState('');
  const dropdownRef = useRef<HTMLDivElement>(null);
  const inputRef = useRef<HTMLInputElement>(null);

  const fieldEntries = Object.entries(fields);
  const hasFilters = Object.keys(filters).length > 0;
  const filterCount = Object.keys(filters).length;

  useEffect(() => {
    const handleClickOutside = (event: MouseEvent) => {
      if (dropdownRef.current && !dropdownRef.current.contains(event.target as Node)) {
        setIsOpen(false);
        setSelectedField(null);
        setInputValue('');
      }
    };

    document.addEventListener('mousedown', handleClickOutside);
    return () => document.removeEventListener('mousedown', handleClickOutside);
  }, []);

  useEffect(() => {
    if (selectedField && inputRef.current) {
      inputRef.current.focus();
    }
  }, [selectedField]);

  const handleFieldSelect = (field: string) => {
    setSelectedField(field);
    setInputValue(filters[field]?.toString() ?? '');
  };

  const handleAddFilter = () => {
    if (!selectedField || !inputValue.trim()) return;

    const fieldType = fields[selectedField];
    let value: string | number | boolean = inputValue.trim();

    // Convert value based on field type
    if (fieldType === 'number') {
      value = Number(value);
      if (isNaN(value)) return;
    } else if (fieldType === 'boolean') {
      value = inputValue.toLowerCase() === 'true';
    }

    onChange({ ...filters, [selectedField]: value });
    setSelectedField(null);
    setInputValue('');
    setIsOpen(false);
  };

  const _handleRemoveFilter = (field: string) => {
    const newFilters = { ...filters };
    delete newFilters[field];
    onChange(newFilters);
  };

  const handleClearAll = () => {
    onChange({});
  };

  const handleKeyDown = (e: React.KeyboardEvent) => {
    if (e.key === 'Enter') {
      handleAddFilter();
    } else if (e.key === 'Escape') {
      setSelectedField(null);
      setInputValue('');
    }
  };

  const getPlaceholder = () => {
    if (!selectedField) return '';
    const fieldType = fields[selectedField];
    switch (fieldType) {
      case 'boolean':
        return 'true / false';
      case 'number':
        return t('details.filters.enterNumber', 'Enter a number...');
      default:
        return t('details.filters.enterValue', 'Enter a value...');
    }
  };

  if (isLoading || fieldEntries.length === 0) {
    return null;
  }

  return (
    <div className="relative" ref={dropdownRef}>
      <div className="flex items-center gap-2">
        <button
          onClick={() => setIsOpen(!isOpen)}
          className={`flex items-center gap-2 px-3 py-1.5 text-xs font-semibold rounded-lg border transition-all ${
            hasFilters
              ? 'bg-primary/10 border-primary/30 text-primary hover:bg-primary/20'
              : 'bg-surface-hover border-border text-text-primary hover:bg-surface'
          }`}
        >
          <ListFilter className="w-4 h-4" />
          <span>{t('details.filters.button', 'Filter')}</span>
          {filterCount > 0 && (
            <span className="bg-primary text-white text-[10px] font-bold px-1.5 py-0.5 rounded-full min-w-[18px] text-center">
              {filterCount}
            </span>
          )}
          {isOpen ? <ChevronUp className="w-4 h-4" /> : <ChevronDown className="w-4 h-4" />}
        </button>

        {hasFilters && (
          <button
            onClick={handleClearAll}
            className="flex items-center gap-1 px-2 py-1.5 text-xs text-text-muted hover:text-text-secondary transition-colors"
          >
            <X className="w-4 h-4" />
            {t('details.filters.clearAll', 'Clear')}
          </button>
        )}
      </div>

      {isOpen && (
        <div className="absolute left-0 mt-2 w-72 bg-surface border border-border rounded-xl shadow-lg z-20 overflow-hidden">
          {!selectedField ? (
            <div className="p-2">
              <div className="px-2 py-1 text-xs font-medium text-text-muted uppercase tracking-wider">
                {t('details.filters.selectField', 'Select field')}
              </div>
              <div className="mt-1 space-y-0.5 max-h-48 overflow-y-auto">
                {fieldEntries.map(([field, type]) => {
                  const isActive = field in filters;
                  return (
                    <button
                      key={field}
                      onClick={() => handleFieldSelect(field)}
                      className={`w-full flex items-center justify-between px-3 py-2 text-sm rounded-lg transition-all ${
                        isActive
                          ? 'bg-primary/10 text-primary'
                          : 'text-text-secondary hover:bg-surface-hover hover:text-text-primary'
                      }`}
                    >
                      <span className="font-medium truncate">{field}</span>
                      <span className="text-xs text-text-muted ml-2">{type}</span>
                    </button>
                  );
                })}
              </div>
            </div>
          ) : (
            <div className="p-3 space-y-3">
              <button
                onClick={() => {
                  setSelectedField(null);
                  setInputValue('');
                }}
                className="flex items-center gap-1 text-xs text-text-secondary hover:text-text-primary transition-colors"
              >
                <ArrowLeft className="w-4 h-4" />
                {t('details.filters.back', 'Back')}
              </button>

              <div>
                <label className="block text-xs text-text-muted mb-1">
                  {selectedField}
                  <span className="ml-1 text-text-muted/60">({fields[selectedField]})</span>
                </label>
                <input
                  ref={inputRef}
                  type={fields[selectedField] === 'number' ? 'number' : 'text'}
                  value={inputValue}
                  onChange={(e) => setInputValue(e.target.value)}
                  onKeyDown={handleKeyDown}
                  placeholder={getPlaceholder()}
                  className="w-full px-3 py-2 text-sm bg-surface-hover border border-border rounded-lg text-text-primary placeholder:text-text-muted focus:outline-none focus:ring-2 focus:ring-primary"
                />
              </div>

              <button
                onClick={handleAddFilter}
                disabled={!inputValue.trim()}
                className="w-full px-3 py-2 text-sm font-medium bg-primary text-white rounded-lg hover:bg-primary/90 disabled:opacity-50 disabled:cursor-not-allowed transition-all"
              >
                {filters[selectedField] !== undefined
                  ? t('details.filters.updateFilter', 'Update Filter')
                  : t('details.filters.addFilter', 'Add Filter')}
              </button>
            </div>
          )}
        </div>
      )}
    </div>
  );
};
