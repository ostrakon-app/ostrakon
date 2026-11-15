import { fireEvent, render, screen } from '@testing-library/react';
import React, { useState } from 'react';
import { SegmentedControl } from '../SegmentedControl';

const options = [
  { value: 'bar', label: 'Bar' },
  { value: 'line', label: 'Line' },
  { value: 'area', label: 'Area' },
];

const Harness: React.FC = () => {
  const [value, setValue] = useState('bar');
  return (
    <SegmentedControl aria-label="Chart type" value={value} onChange={setValue} options={options} />
  );
};

describe('SegmentedControl', () => {
  it('renders a radiogroup with the selected option checked', () => {
    render(<Harness />);

    expect(screen.getByRole('radiogroup', { name: 'Chart type' })).toBeInTheDocument();
    expect(screen.getByRole('radio', { name: 'Bar' })).toHaveAttribute('aria-checked', 'true');
    expect(screen.getByRole('radio', { name: 'Line' })).toHaveAttribute('aria-checked', 'false');
  });

  it('selects an option on click', () => {
    const onChange = vi.fn();

    render(
      <SegmentedControl
        aria-label="Chart type"
        value="bar"
        onChange={onChange}
        options={options}
      />,
    );

    fireEvent.click(screen.getByRole('radio', { name: 'Area' }));

    expect(onChange).toHaveBeenCalledWith('area');
  });

  it('moves the selection with arrow keys and wraps around', () => {
    render(<Harness />);

    fireEvent.keyDown(screen.getByRole('radio', { name: 'Bar' }), { key: 'ArrowRight' });
    expect(screen.getByRole('radio', { name: 'Line' })).toHaveAttribute('aria-checked', 'true');

    fireEvent.keyDown(screen.getByRole('radio', { name: 'Line' }), { key: 'ArrowLeft' });
    expect(screen.getByRole('radio', { name: 'Bar' })).toHaveAttribute('aria-checked', 'true');

    fireEvent.keyDown(screen.getByRole('radio', { name: 'Bar' }), { key: 'ArrowLeft' });
    expect(screen.getByRole('radio', { name: 'Area' })).toHaveAttribute('aria-checked', 'true');
  });

  it('supports Home and End', () => {
    render(<Harness />);

    fireEvent.keyDown(screen.getByRole('radio', { name: 'Bar' }), { key: 'End' });
    expect(screen.getByRole('radio', { name: 'Area' })).toHaveAttribute('aria-checked', 'true');

    fireEvent.keyDown(screen.getByRole('radio', { name: 'Area' }), { key: 'Home' });
    expect(screen.getByRole('radio', { name: 'Bar' })).toHaveAttribute('aria-checked', 'true');
  });

  it('skips disabled options in keyboard navigation', () => {
    const withDisabled = [
      { value: 'bar', label: 'Bar' },
      { value: 'line', label: 'Line', disabled: true },
      { value: 'area', label: 'Area' },
    ];
    const onChange = vi.fn();

    render(
      <SegmentedControl
        aria-label="Chart type"
        value="bar"
        onChange={onChange}
        options={withDisabled}
      />,
    );

    fireEvent.keyDown(screen.getByRole('radio', { name: 'Bar' }), { key: 'ArrowRight' });
    expect(onChange).toHaveBeenCalledWith('area');

    fireEvent.click(screen.getByRole('radio', { name: 'Line' }));
    expect(onChange).not.toHaveBeenCalledWith('line');
  });

  it('keeps the selected option in the tab order', () => {
    render(<Harness />);

    expect(screen.getByRole('radio', { name: 'Bar' })).toHaveAttribute('tabindex', '0');
    expect(screen.getByRole('radio', { name: 'Line' })).toHaveAttribute('tabindex', '-1');
  });
});
