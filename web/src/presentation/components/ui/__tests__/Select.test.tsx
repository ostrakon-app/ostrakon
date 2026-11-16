import { fireEvent, render, screen, within } from '@testing-library/react';
import React, { useState } from 'react';
import { Select, SelectOption } from '../Select';

const options: SelectOption[] = [
  { value: '1h', label: 'Last hour' },
  { value: '24h', label: 'Last 24 hours' },
  { value: '7d', label: 'Last 7 days' },
];

const Harness: React.FC<{ initial?: string }> = ({ initial = '' }) => {
  const [value, setValue] = useState(initial);
  return <Select aria-label="Time range" value={value} onChange={setValue} options={options} />;
};

describe('Select', () => {
  it('renders a collapsed combobox with the selected label', () => {
    render(<Harness initial="24h" />);

    const trigger = screen.getByRole('combobox', { name: 'Time range' });
    expect(trigger).toHaveAttribute('aria-expanded', 'false');
    expect(trigger).toHaveAttribute('aria-controls');
    expect(trigger).toHaveTextContent('Last 24 hours');
  });

  it('opens on click and lists options with the selected one marked', () => {
    render(<Harness initial="1h" />);

    fireEvent.click(screen.getByRole('combobox'));

    expect(screen.getByRole('combobox')).toHaveAttribute('aria-expanded', 'true');
    expect(screen.getByRole('listbox')).toBeInTheDocument();
    expect(screen.getAllByRole('option')).toHaveLength(3);
    expect(screen.getByRole('option', { name: 'Last hour' })).toHaveAttribute(
      'aria-selected',
      'true',
    );
  });

  it('selects an option on click, closes and returns focus to the trigger', () => {
    render(<Harness />);

    fireEvent.click(screen.getByRole('combobox'));
    fireEvent.click(screen.getByRole('option', { name: 'Last 7 days' }));

    expect(screen.getByRole('combobox')).toHaveTextContent('Last 7 days');
    expect(screen.queryByRole('listbox')).not.toBeInTheDocument();
    expect(screen.getByRole('combobox')).toHaveAttribute('aria-expanded', 'false');
    expect(screen.getByRole('combobox')).toHaveFocus();
  });

  it('opens with Enter and closes with Escape returning focus', () => {
    render(<Harness initial="1h" />);

    const trigger = screen.getByRole('combobox');
    trigger.focus();
    fireEvent.keyDown(trigger, { key: 'Enter' });
    expect(trigger).toHaveAttribute('aria-expanded', 'true');

    fireEvent.keyDown(trigger, { key: 'Escape' });
    expect(trigger).toHaveAttribute('aria-expanded', 'false');
    expect(trigger).toHaveFocus();
  });

  it('opens with Space', () => {
    render(<Harness />);

    const trigger = screen.getByRole('combobox');
    trigger.focus();
    fireEvent.keyDown(trigger, { key: ' ' });

    expect(trigger).toHaveAttribute('aria-expanded', 'true');
  });

  it('moves the active option with arrow keys and Home/End', () => {
    render(<Harness initial="1h" />);

    const trigger = screen.getByRole('combobox');
    trigger.focus();

    fireEvent.keyDown(trigger, { key: 'ArrowDown' });
    expect(trigger).toHaveAttribute('aria-expanded', 'true');

    fireEvent.keyDown(trigger, { key: 'ArrowDown' });
    expect(trigger).toHaveAttribute(
      'aria-activedescendant',
      screen.getByRole('option', { name: 'Last 24 hours' }).id,
    );

    fireEvent.keyDown(trigger, { key: 'End' });
    expect(trigger).toHaveAttribute(
      'aria-activedescendant',
      screen.getByRole('option', { name: 'Last 7 days' }).id,
    );

    fireEvent.keyDown(trigger, { key: 'Home' });
    expect(trigger).toHaveAttribute(
      'aria-activedescendant',
      screen.getByRole('option', { name: 'Last hour' }).id,
    );
  });

  it('selects the active option with Enter', () => {
    render(<Harness initial="1h" />);

    const trigger = screen.getByRole('combobox');
    trigger.focus();

    fireEvent.keyDown(trigger, { key: 'ArrowDown' });
    fireEvent.keyDown(trigger, { key: 'ArrowDown' });
    fireEvent.keyDown(trigger, { key: 'Enter' });

    expect(screen.getByRole('combobox')).toHaveTextContent('Last 24 hours');
    expect(screen.queryByRole('listbox')).not.toBeInTheDocument();
  });

  it('closes on Tab', () => {
    render(<Harness initial="1h" />);

    const trigger = screen.getByRole('combobox');
    trigger.focus();
    fireEvent.keyDown(trigger, { key: 'ArrowDown' });
    fireEvent.keyDown(trigger, { key: 'Tab' });

    expect(trigger).toHaveAttribute('aria-expanded', 'false');
  });

  it('does not select disabled options', () => {
    const withDisabled: SelectOption[] = [
      { value: '1h', label: 'Last hour' },
      { value: '24h', label: 'Last 24 hours', disabled: true },
      { value: '7d', label: 'Last 7 days' },
    ];
    const onChange = vi.fn();

    render(<Select aria-label="Time range" value="" onChange={onChange} options={withDisabled} />);

    fireEvent.click(screen.getByRole('combobox'));

    const disabled = screen.getByRole('option', { name: 'Last 24 hours' });
    expect(disabled).toHaveAttribute('aria-disabled', 'true');

    fireEvent.click(disabled);
    expect(onChange).not.toHaveBeenCalled();
    expect(screen.getByRole('combobox')).toHaveAttribute('aria-expanded', 'true');
  });

  it('skips disabled options in keyboard navigation', () => {
    const withDisabled: SelectOption[] = [
      { value: '1h', label: 'Last hour' },
      { value: '24h', label: 'Last 24 hours', disabled: true },
      { value: '7d', label: 'Last 7 days' },
    ];

    render(<Select aria-label="Time range" value="1h" onChange={vi.fn()} options={withDisabled} />);

    const trigger = screen.getByRole('combobox');
    trigger.focus();
    fireEvent.keyDown(trigger, { key: 'ArrowDown' });
    fireEvent.keyDown(trigger, { key: 'ArrowDown' });

    expect(trigger).toHaveAttribute(
      'aria-activedescendant',
      screen.getByRole('option', { name: 'Last 7 days' }).id,
    );
  });

  it('jumps to a matching option with typeahead', () => {
    const fruits: SelectOption[] = [
      { value: 'apple', label: 'Apple' },
      { value: 'banana', label: 'Banana' },
      { value: 'cherry', label: 'Cherry' },
    ];

    render(<Select aria-label="Fruit" value="apple" onChange={vi.fn()} options={fruits} />);

    const trigger = screen.getByRole('combobox');
    trigger.focus();
    fireEvent.keyDown(trigger, { key: 'ArrowDown' });
    fireEvent.keyDown(trigger, { key: 'c' });

    expect(trigger).toHaveAttribute(
      'aria-activedescendant',
      screen.getByRole('option', { name: 'Cherry' }).id,
    );
  });

  it('closes on outside click', () => {
    render(<Harness initial="1h" />);

    fireEvent.click(screen.getByRole('combobox'));
    expect(screen.getByRole('combobox')).toHaveAttribute('aria-expanded', 'true');

    fireEvent.mouseDown(document.body);
    expect(screen.getByRole('combobox')).toHaveAttribute('aria-expanded', 'false');
  });

  it('renders group labels for grouped options', () => {
    const grouped = [
      {
        label: 'Short',
        options: [
          { value: '1h', label: 'Last hour' },
          { value: '24h', label: 'Last 24 hours' },
        ],
      },
      { label: 'Long', options: [{ value: '7d', label: 'Last 7 days' }] },
    ];

    render(<Select aria-label="Time range" value="1h" onChange={vi.fn()} options={grouped} />);

    fireEvent.click(screen.getByRole('combobox'));

    expect(screen.getByRole('group', { name: 'Short' })).toBeInTheDocument();
    expect(screen.getByRole('group', { name: 'Long' })).toBeInTheDocument();
    expect(screen.getByText('Short')).toBeInTheDocument();
    expect(screen.getByText('Long')).toBeInTheDocument();
    expect(screen.getAllByRole('option')).toHaveLength(3);
  });

  it('renders the footer slot inside the popover', () => {
    render(
      <Select
        aria-label="Time range"
        value=""
        onChange={vi.fn()}
        options={options}
        footer={<button type="button" aria-label="Custom range" />}
      />,
    );

    fireEvent.click(screen.getByRole('combobox'));

    expect(screen.getByRole('button', { name: 'Custom range' })).toBeInTheDocument();
  });

  it('passes a close callback to a footer render prop', () => {
    render(
      <Select
        aria-label="Time range"
        value=""
        onChange={vi.fn()}
        options={options}
        footer={(close) => (
          <button type="button" aria-label="Custom range" onClick={close} />
        )}
      />,
    );

    fireEvent.click(screen.getByRole('combobox'));
    expect(screen.getByRole('combobox')).toHaveAttribute('aria-expanded', 'true');

    fireEvent.click(screen.getByRole('button', { name: 'Custom range' }));

    expect(screen.getByRole('combobox')).toHaveAttribute('aria-expanded', 'false');
    expect(screen.queryByRole('listbox')).not.toBeInTheDocument();
  });

  it('shows the placeholder when no value is selected', () => {
    render(
      <Select
        aria-label="Time range"
        value=""
        onChange={vi.fn()}
        options={options}
        placeholder="Pick a range"
      />,
    );

    expect(screen.getByRole('combobox')).toHaveTextContent('Pick a range');
  });

  it('does not set an active descendant when every option is disabled', () => {
    const allDisabled: SelectOption[] = [
      { value: '1h', label: 'Last hour', disabled: true },
      { value: '24h', label: 'Last 24 hours', disabled: true },
    ];

    render(<Select aria-label="Time range" value="" onChange={vi.fn()} options={allDisabled} />);

    const trigger = screen.getByRole('combobox');
    trigger.focus();
    fireEvent.keyDown(trigger, { key: 'ArrowDown' });
    fireEvent.keyDown(trigger, { key: 'Home' });
    fireEvent.keyDown(trigger, { key: 'End' });

    expect(trigger).not.toHaveAttribute('aria-activedescendant');
  });

  it('disables the trigger and does not open the list when disabled', () => {
    render(<Select aria-label="Time range" value="1h" onChange={vi.fn()} options={options} disabled />);

    const trigger = screen.getByRole('combobox');
    expect(trigger).toBeDisabled();

    fireEvent.click(trigger);

    expect(trigger).toHaveAttribute('aria-expanded', 'false');
    expect(screen.queryByRole('listbox')).not.toBeInTheDocument();
  });

  it('applies the className to the root wrapper', () => {
    render(
      <Select
        aria-label="Time range"
        value="1h"
        onChange={vi.fn()}
        options={options}
        className="min-w-[180px] flex-1"
      />,
    );

    expect(screen.getByRole('combobox').parentElement).toHaveClass('min-w-[180px]', 'flex-1');
  });

  it('renders a leading node before the selected label', () => {
    render(
      <Select
        aria-label="Fruit"
        value="apple"
        onChange={vi.fn()}
        options={[
          { value: 'apple', label: 'Apple' },
          { value: 'banana', label: 'Banana' },
        ]}
        leading={<span aria-hidden="true" data-testid="leading-dot" />}
      />,
    );

    const trigger = screen.getByRole('combobox');
    expect(within(trigger).getByTestId('leading-dot')).toBeInTheDocument();
    expect(trigger).toHaveTextContent('Apple');
  });
});
