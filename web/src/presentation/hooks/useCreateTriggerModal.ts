import { useCreateTriggerModalStore } from '../stores/createTriggerModalStore';

export const useCreateTriggerModal = () => {
  const { isOpen, open, close } = useCreateTriggerModalStore();
  return { isOpen, open, close };
};
