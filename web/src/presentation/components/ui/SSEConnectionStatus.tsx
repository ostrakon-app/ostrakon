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
    color: 'bg-success',
    labelKey: 'sse.connected',
    animatePulse: false,
  },
  [SSEConnectionState.CONNECTING]: {
    color: 'bg-warning',
    labelKey: 'sse.connecting',
    animatePulse: true,
  },
  [SSEConnectionState.RECONNECTING]: {
    color: 'bg-warning',
    labelKey: 'sse.reconnecting',
    animatePulse: true,
  },
  [SSEConnectionState.DISCONNECTED]: {
    color: 'bg-text-muted',
    labelKey: 'sse.disconnected',
    animatePulse: false,
  },
  [SSEConnectionState.ERROR]: {
    color: 'bg-error',
    labelKey: 'sse.error',
    animatePulse: false,
  },
};

export const SSEConnectionStatus: React.FC<SSEConnectionStatusProps> = ({
  state,
  lastHeartbeat,
  showDetails = false,
}) => {
  const { t, i18n } = useTranslation('common');
  const config = stateConfig[state];

  return (
    <div className="flex items-center gap-2 text-sm">
      <span
        className={`size-2 rounded-full ${config.color} ${config.animatePulse ? 'animate-pulse' : ''}`}
      />
      <span className="text-text-secondary">{t(config.labelKey)}</span>
      {showDetails && lastHeartbeat && state === SSEConnectionState.CONNECTED && (
        <span className="text-text-secondary text-xs">
          {t('sse.lastPing', { time: lastHeartbeat.toLocaleTimeString(i18n.language) })}
        </span>
      )}
    </div>
  );
};
