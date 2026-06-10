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
  onConfirm: (() => void) | null;
  onCancel: (() => void) | null;

  show: (options: ConfirmOptions) => Promise<boolean>;
  close: () => void;
}

export const useConfirmStore = create<ConfirmState>((set, get) => ({
  isOpen: false,
  options: null,
  onConfirm: null,
  onCancel: null,

  show: (options: ConfirmOptions) => {
    return new Promise<boolean>((resolve) => {
      set({
        isOpen: true,
        options,
        onConfirm: () => {
          set({ isOpen: false, options: null, onConfirm: null, onCancel: null });
          resolve(true);
        },
        onCancel: () => {
          set({ isOpen: false, options: null, onConfirm: null, onCancel: null });
          resolve(false);
        },
      });
    });
  },

  close: () => {
    const state = get();
    state.onCancel?.();
  },
}));
