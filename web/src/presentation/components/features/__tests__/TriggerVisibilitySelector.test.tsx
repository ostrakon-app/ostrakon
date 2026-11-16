import { fireEvent, render, screen } from '@testing-library/react';
import React from 'react';
import '@/shared/i18n';
import { TriggerVisibilitySelector } from '../TriggerVisibilitySelector';

describe('TriggerVisibilitySelector', () => {
  it('marks the current level and describes it', () => {
    render(
      <TriggerVisibilitySelector value="private" onChange={vi.fn()} keyPrefix="create.visibility" />,
    );

    expect(screen.getByRole('radio', { name: 'Private' })).toHaveAttribute('aria-checked', 'true');
    expect(screen.getByRole('radio', { name: 'Public' })).toHaveAttribute('aria-checked', 'false');
    expect(screen.getByText(/Only you/)).toBeInTheDocument();
  });

  it('reports the chosen level', () => {
    const onChange = vi.fn();
    render(
      <TriggerVisibilitySelector value="private" onChange={onChange} keyPrefix="settings.visibility" />,
    );

    fireEvent.click(screen.getByRole('radio', { name: 'Public' }));

    expect(onChange).toHaveBeenCalledWith('public');
  });
});
