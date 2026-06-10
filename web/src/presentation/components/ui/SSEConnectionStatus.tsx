import React from 'react';
import { useTranslation } from 'react-i18next';
import { SSEConnectionState } from '../../../domain/entities/SSEEvent';

interface SSEConnectionStatusProps {
  state: SSEConnectionState;
  lastHeartbeat?: Date | null;
  showDetails?: boolean;
}

const stateConfig: Record<SSEConnectionState, { color: string; labelKey: string; animatePulse: boolean }> = {
  [SSEConnectionState.CONNECTED]: {
    color: 'bg-green-500',
    labelKey: 'sse.connected',
    animatePulse: false,
  },
  [SSEConnectionState.CONNECTING]: {
    color: 'bg-yellow-500',
    labelKey: 'sse.connecting',
    animatePulse: true,
  },
  [SSEConnectionState.RECONNECTING]: {
    color: 'bg-yellow-500',
    labelKey: 'sse.reconnecting',
    animatePulse: true,
  },
  [SSEConnectionState.DISCONNECTED]: {
    color: 'bg-slate-500',
    labelKey: 'sse.disconnected',
    animatePulse: false,
  },
  [SSEConnectionState.ERROR]: {
    color: 'bg-red-500',
    labelKey: 'sse.error',
    animatePulse: false,
  },
};

export const SSEConnectionStatus: React.FC<SSEConnectionStatusProps> = ({
  state,
  lastHeartbeat,
  showDetails = false,
}) => {
  const { t } = useTranslation('common');
  const config = stateConfig[state];

  return (
    <div className="flex items-center gap-2 text-sm">
      <span
        className={`size-2 rounded-full ${config.color} ${config.animatePulse ? 'animate-pulse' : ''}`}
      />
      <span className="text-slate-400">{t(config.labelKey)}</span>
      {showDetails && lastHeartbeat && state === SSEConnectionState.CONNECTED && (
        <span className="text-slate-500 text-xs">
          {t('sse.lastPing', { time: lastHeartbeat.toLocaleTimeString() })}
        </span>
      )}
    </div>
  );
};
