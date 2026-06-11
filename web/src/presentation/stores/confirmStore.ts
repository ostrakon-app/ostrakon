import { create } from 'zustand';

interface ConfirmOptions {
  title: string;
  message: string;
  confirmText?: string;
  cancelText?: string;
  variant?: 'danger' | 'warning' | 'info';
}

interface ConfirmState {
  isOpen: boolean;
  options: ConfirmOptions | null;

  show: (options: ConfirmOptions) => Promise<boolean>;
  confirm: () => void;
  cancel: () => void;
}

let resolvePromise: ((value: boolean) => void) | null = null;

export const useConfirmStore = create<ConfirmState>()((set) => ({
  isOpen: false,
  options: null,

  show: (options: ConfirmOptions) => {
    return new Promise<boolean>((resolve) => {
      resolvePromise = resolve;
      set({ isOpen: true, options });
    });
  },

  confirm: () => {
    set({ isOpen: false, options: null });
    resolvePromise?.(true);
    resolvePromise = null;
  },

  cancel: () => {
    set({ isOpen: false, options: null });
    resolvePromise?.(false);
    resolvePromise = null;
  },
}));
