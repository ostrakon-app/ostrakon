import React, { useEffect, useState } from 'react';

const FLASH_MS = 700;

interface FlashValueProps {
  value: number;
  className?: string;
  defaultColorClass: string;
}

/** Counter that flashes success while its value increases. */
export const FlashValue: React.FC<FlashValueProps> = ({
  value,
  className = '',
  defaultColorClass,
}) => {
  const [previous, setPrevious] = useState(value);
  const [flash, setFlash] = useState(false);

  // Adjusting state during render is React's documented pattern for deriving
  // state from props: no extra commit, and the first render never flashes.
  if (value !== previous) {
    setPrevious(value);
    setFlash(value > previous);
  }

  useEffect(() => {
    if (!flash) return undefined;
    const timeout = setTimeout(() => setFlash(false), FLASH_MS);
    return () => clearTimeout(timeout);
  }, [flash]);

  return (
    <span
      className={`${className} transition-colors ${flash ? 'text-success' : defaultColorClass}`}
    >
      {value.toLocaleString()}
    </span>
  );
};
