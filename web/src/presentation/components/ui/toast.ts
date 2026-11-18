import { toast } from 'sonner';

export const toastSuccess = (message: string) => {
  toast.success(message);
};

export const toastError = (message: string, action?: { label: string; onClick: () => void }) => {
  toast.error(message, action ? { action } : undefined);
};

export { toast };
