import { create } from 'zustand';

interface ListTruncationState {
  // True when the last owner=all trigger list came back cut at the API cap
  // (response header X-Truncated: true).
  triggersTruncated: boolean;
  setTriggersTruncated: (value: boolean) => void;
}

export const useListTruncationStore = create<ListTruncationState>()((set) => ({
  triggersTruncated: false,
  setTriggersTruncated: (triggersTruncated) => {
    set({ triggersTruncated });
  },
}));
