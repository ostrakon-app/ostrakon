import { create } from 'zustand';

interface CreateTriggerModalState {
  isOpen: boolean;
  open: () => void;
  close: () => void;
}

export const useCreateTriggerModalStore = create<CreateTriggerModalState>()((set) => ({
  isOpen: false,
  open: () => set({ isOpen: true }),
  close: () => set({ isOpen: false }),
}));
