import { render, screen } from '@testing-library/react';
import React from 'react';
import { Button } from '../Button';

describe('Button', () => {
  it('uses the primary foreground token on the primary variant', () => {
    render(<Button variant="primary">{'Create'}</Button>);

    const button = screen.getByRole('button');
    expect(button).toHaveClass('bg-primary', 'text-primary-fg');
    expect(button).not.toHaveClass('text-text-primary');
  });

  it('defaults to the primary variant', () => {
    render(<Button>{'Save'}</Button>);

    expect(screen.getByRole('button')).toHaveClass('text-primary-fg');
  });
});
