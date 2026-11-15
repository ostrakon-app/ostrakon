import { fireEvent, render, screen } from '@testing-library/react';
import React, { useState } from 'react';
import { Tabs } from '../Tabs';

const Harness: React.FC = () => {
  const [value, setValue] = useState('one');
  return (
    <Tabs
      value={value}
      onValueChange={setValue}
      items={[
        { id: 'one', label: 'First', content: 'Panel one' },
        { id: 'two', label: 'Second', content: 'Panel two' },
      ]}
    />
  );
};

describe('Tabs', () => {
  it('shows the active panel and switches on click', () => {
    render(<Harness />);
    expect(screen.getByRole('tabpanel')).toHaveTextContent('Panel one');

    fireEvent.click(screen.getByRole('tab', { name: 'Second' }));

    expect(screen.getByRole('tabpanel')).toHaveTextContent('Panel two');
  });

  it('moves selection with arrow keys', () => {
    render(<Harness />);
    fireEvent.keyDown(screen.getByRole('tab', { name: 'First' }), { key: 'ArrowRight' });

    expect(screen.getByRole('tab', { name: 'Second' })).toHaveAttribute('aria-selected', 'true');
    expect(screen.getByRole('tabpanel')).toHaveTextContent('Panel two');
  });
});
