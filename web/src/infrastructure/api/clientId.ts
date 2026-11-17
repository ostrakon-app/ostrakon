// Per-tab identity sent on authenticated requests (X-Becounted-Client-Id) and
// echoed back by the API in the SSE `source.client_id`, so a tab skips only the
// events it emitted itself (already counted optimistically). Kept in memory on
// purpose: a duplicated tab copies sessionStorage and would share the id.
export const CLIENT_ID_HEADER = 'X-Becounted-Client-Id';

const generateClientId = (): string =>
  typeof crypto !== 'undefined' && typeof crypto.randomUUID === 'function'
    ? crypto.randomUUID()
    : `${Date.now().toString(36)}${Math.random().toString(36).slice(2, 12)}`.padEnd(8, '0');

const clientId = generateClientId();

export const getClientId = (): string => clientId;

/** True when an SSE source is a JWT event emitted by this very tab. */
export const isOwnTabEvent = (source: { authType?: string; clientId?: string }): boolean =>
  source.authType === 'jwt' && !!source.clientId && source.clientId === clientId;
