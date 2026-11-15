import { render, screen } from '@testing-library/react';
import React from 'react';
import { Badge } from '../Badge';

describe('Badge', () => {
  it('renders children with a semantic variant', () => {
    render(<Badge variant="error">{'public'}</Badge>);

    expect(screen.getByText('public')).toHaveClass('text-error');
  });
});
