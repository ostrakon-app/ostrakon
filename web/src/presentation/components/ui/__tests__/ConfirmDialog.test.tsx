import { fireEvent, render, screen } from '@testing-library/react';
import React from 'react';
import { I18nextProvider } from 'react-i18next';
import i18n from '@/shared/i18n';
import { ConfirmDialog } from '../ConfirmDialog';

describe('ConfirmDialog', () => {
  it('renders title, consequence and destructive confirm action', () => {
    const onConfirm = vi.fn();
    const onOpenChange = vi.fn();

    render(
      <I18nextProvider i18n={i18n}>
        <ConfirmDialog
          open
          onOpenChange={onOpenChange}
          title="Delete trigger"
          consequence="This removes the counter and all of its events."
          onConfirm={onConfirm}
        />
      </I18nextProvider>,
    );

    expect(screen.getByText('Delete trigger')).toBeInTheDocument();
    expect(screen.getByText('This removes the counter and all of its events.')).toBeInTheDocument();

    fireEvent.click(screen.getByRole('button', { name: /delete/i }));

    expect(onConfirm).toHaveBeenCalledTimes(1);
  });

  it('cancels via the cancel action', () => {
    const onConfirm = vi.fn();
    const onOpenChange = vi.fn();

    render(
      <I18nextProvider i18n={i18n}>
        <ConfirmDialog
          open
          onOpenChange={onOpenChange}
          title="Delete trigger"
          consequence="This removes the counter and all of its events."
          onConfirm={onConfirm}
        />
      </I18nextProvider>,
    );

    fireEvent.click(screen.getByRole('button', { name: /cancel/i }));

    expect(onOpenChange).toHaveBeenCalledWith(false);
    expect(onConfirm).not.toHaveBeenCalled();
  });
});
