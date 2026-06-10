import { Radio } from 'lucide-react';
import React from 'react';
import { SSEConnectionState } from '../../../domain/entities/SSEEvent';
import { SSEConnectionStatus } from './SSEConnectionStatus';

interface LiveStatusBubbleProps {
  state: SSEConnectionState;
  lastHeartbeat?: Date | null;
  className?: string;
}

export const LiveStatusBubble: React.FC<LiveStatusBubbleProps> = ({
  state,
  lastHeartbeat,
  className = '',
}) => (
  <div className={`fixed right-4 bottom-4 z-20 ${className}`}>
    <div className="flex items-center gap-3 rounded-full bg-surface/90 border border-border px-4 py-2 shadow-lg backdrop-blur">
      <span className="flex size-8 items-center justify-center rounded-full bg-surface-hover text-text-primary">
        <Radio className="w-5 h-5" />
      </span>
      <SSEConnectionStatus state={state} lastHeartbeat={lastHeartbeat} showDetails />
    </div>
  </div>
);
