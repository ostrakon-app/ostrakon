import { useConfirmStore } from '../stores/confirmStore';

export const useConfirm = () => {
  const show = useConfirmStore((state) => state.show);

  return {
    confirm: show,
  };
};
