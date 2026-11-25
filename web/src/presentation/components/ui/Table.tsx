import { ArrowDown, ArrowUp, ChevronsUpDown } from 'lucide-react';
import React, { useMemo, useState } from 'react';
import { useTranslation } from 'react-i18next';
import { Line, LineChart, ResponsiveContainer } from 'recharts';

export interface TableColumn {
  id: string;
  label: string;
  align?: 'left' | 'right';
  sortable?: boolean;
  sortValue?: (cell: React.ReactNode) => string | number;
}

export type TableRow = Record<string, React.ReactNode>;

type SortState = { id: string; dir: 'asc' | 'desc' } | null;

interface DataTableProps {
  columns: TableColumn[];
  rows: TableRow[];
  initialSort?: SortState;
  rowKey?: (row: TableRow, index: number) => string;
  onRowClick?: (row: TableRow) => void;
  // Rendered as a full-width row inside the table when there are no rows, so
  // empty states keep the table frame instead of becoming a separate card.
  emptyMessage?: React.ReactNode;
  className?: string;
}

export const DataTable: React.FC<DataTableProps> = ({
  columns,
  rows,
  initialSort = null,
  rowKey,
  onRowClick,
  emptyMessage,
  className = '',
}) => {
  const [sort, setSort] = useState<SortState>(initialSort);

  const sortedRows = useMemo(() => {
    if (!sort) return rows;
    const column = columns.find((entry) => entry.id === sort.id);
    if (!column) return rows;
    const extract = column.sortValue ?? ((cell: React.ReactNode) => String(cell));

    return [...rows].sort((left, right) => {
      const leftValue = extract(left[column.id]);
      const rightValue = extract(right[column.id]);
      if (typeof leftValue === 'number' && typeof rightValue === 'number') {
        return sort.dir === 'asc' ? leftValue - rightValue : rightValue - leftValue;
      }
      const comparison = String(leftValue).localeCompare(String(rightValue));
      return sort.dir === 'asc' ? comparison : -comparison;
    });
  }, [rows, columns, sort]);

  const handleSort = (column: TableColumn) => {
    if (!column.sortable) return;
    setSort((previous) => {
      if (previous?.id !== column.id) return { id: column.id, dir: 'asc' };
      if (previous.dir === 'asc') return { id: column.id, dir: 'desc' };
      return null;
    });
  };

  return (
    <div className={`overflow-x-auto rounded-lg border border-border bg-surface ${className}`}>
      <table className="w-full min-w-max border-collapse text-sm">
        <thead>
          <tr className="border-b border-border">
            {columns.map((column) => (
              <th
                key={column.id}
                className={`px-4 py-2.5 text-xs font-medium uppercase tracking-widest text-text-secondary ${
                  column.align === 'right' ? 'text-right' : 'text-left'
                }`}
              >
                {column.sortable ? (
                  <button
                    type="button"
                    onClick={() => handleSort(column)}
                    className={`inline-flex items-center gap-1 rounded uppercase tracking-widest outline-none hover:text-text-primary focus-visible:ring-2 focus-visible:ring-primary ${
                      column.align === 'right' ? 'flex-row-reverse' : ''
                    }`}
                  >
                    {column.label}
                    {sort?.id === column.id ? (
                      sort.dir === 'asc' ? (
                        <ArrowUp className="h-3 w-3" />
                      ) : (
                        <ArrowDown className="h-3 w-3" />
                      )
                    ) : (
                      <ChevronsUpDown className="h-3 w-3 opacity-60" />
                    )}
                  </button>
                ) : (
                  column.label
                )}
              </th>
            ))}
          </tr>
        </thead>
        <tbody>
          {sortedRows.length === 0 && emptyMessage !== undefined ? (
            <tr>
              <td
                colSpan={columns.length}
                className="border-t border-border px-6 py-6 text-center text-text-secondary"
              >
                {emptyMessage}
              </td>
            </tr>
          ) : null}
          {sortedRows.map((row, index) => (
            <tr
              key={rowKey ? rowKey(row, index) : index}
              tabIndex={onRowClick ? 0 : undefined}
              onClick={onRowClick ? () => onRowClick(row) : undefined}
              onKeyDown={
                onRowClick
                  ? (event) => {
                      // Ignore keys pressed on interactive children (e.g. the Fire button).
                      if (event.target !== event.currentTarget) return;
                      if (event.key === 'Enter' || event.key === ' ') {
                        event.preventDefault();
                        onRowClick(row);
                      }
                    }
                  : undefined
              }
              className={`border-b border-border last:border-b-0 ${
                onRowClick
                  ? 'cursor-pointer outline-none hover:bg-surface-hover focus-visible:ring-2 focus-visible:ring-primary'
                  : ''
              }`}
            >
              {columns.map((column) => (
                <td
                  key={column.id}
                  className={`px-4 py-2.5 text-text-secondary ${
                    column.align === 'right' ? 'text-right' : 'text-left'
                  }`}
                >
                  {row[column.id]}
                </td>
              ))}
            </tr>
          ))}
        </tbody>
      </table>
    </div>
  );
};

interface SparklineCellProps {
  data: number[];
  color?: string;
  className?: string;
  /** No stats for this row (skipped by the API): a dash, never a flat line that reads as 0 events. */
  unavailable?: boolean;
}

export const SparklineCell: React.FC<SparklineCellProps> = ({
  data,
  color = 'var(--color-primary)',
  className = 'w-20',
  unavailable = false,
}) => {
  const { t } = useTranslation('common');

  if (unavailable) {
    return (
      <div
        className={`text-text-secondary flex h-6 items-center justify-center text-xs ${className}`}
        title={t('statsUnavailable')}
        aria-label={t('statsUnavailable')}
      >
        —
      </div>
    );
  }

  const points = data.map((value, index) => ({ index, value }));

  return (
    <div className={`h-6 ${className}`}>
      <ResponsiveContainer width="100%" height="100%">
        <LineChart data={points}>
          <Line
            type="monotone"
            dataKey="value"
            stroke={color}
            strokeWidth={1.5}
            dot={false}
            isAnimationActive={false}
          />
        </LineChart>
      </ResponsiveContainer>
    </div>
  );
};
