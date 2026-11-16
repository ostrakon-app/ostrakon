import { fireEvent, render, screen, within } from '@testing-library/react';
import React from 'react';
import '@/shared/i18n';
import { DataTable, SparklineCell } from '../Table';

const columns = [
  { id: 'name', label: 'Name', sortable: true },
  {
    id: 'count',
    label: 'Count',
    align: 'right' as const,
    sortable: true,
    sortValue: (cell: React.ReactNode) => Number(cell),
  },
];

const rows = [
  { name: 'Alpha', count: 3 },
  { name: 'Beta', count: 1 },
];

describe('DataTable', () => {
  it('sorts rows by a sortable column', () => {
    render(<DataTable columns={columns} rows={rows} />);

    const nameHeader = screen.getByRole('button', { name: /name/i });

    fireEvent.click(nameHeader);
    expect(screen.getAllByRole('cell')[0]).toHaveTextContent('Alpha');

    fireEvent.click(nameHeader);
    expect(screen.getAllByRole('cell')[0]).toHaveTextContent('Beta');
  });

  it('sorts numerically when a sortValue accessor is provided', () => {
    render(<DataTable columns={columns} rows={rows} />);

    fireEvent.click(screen.getByRole('button', { name: /count/i }));

    expect(screen.getAllByRole('cell')[1]).toHaveTextContent('1');
  });

  it('renders the empty message as a row inside the table', () => {
    render(<DataTable columns={columns} rows={[]} emptyMessage="Nothing here" />);

    const table = screen.getByRole('table');
    expect(within(table).getByText('Nothing here')).toBeInTheDocument();
  });
});

describe('SparklineCell', () => {
  it('draws no line and labels the cell when the stats are unavailable', () => {
    render(<SparklineCell data={[0, 0, 0]} unavailable />);

    expect(screen.getByLabelText('Stats unavailable for this trigger')).toHaveTextContent('—');
  });

  it('stays a plain chart container when the stats are available', () => {
    render(<SparklineCell data={[0, 0, 0]} />);

    expect(screen.queryByLabelText('Stats unavailable for this trigger')).not.toBeInTheDocument();
  });
});
