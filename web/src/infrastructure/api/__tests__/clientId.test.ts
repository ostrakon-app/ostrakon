import { describe, it, expect } from 'vitest';
import { getClientId, isOwnTabEvent } from '../clientId';

describe('clientId', () => {
  it('is stable within the page and fits the API format', () => {
    expect(getClientId()).toBe(getClientId());
    expect(getClientId()).toMatch(/^[A-Za-z0-9_-]{8,64}$/);
  });

  it('recognises only a JWT event carrying this tab id', () => {
    const id = getClientId();
    expect(isOwnTabEvent({ authType: 'jwt', clientId: id })).toBe(true);
    expect(isOwnTabEvent({ authType: 'jwt', clientId: 'other-tab-0001' })).toBe(false);
    expect(isOwnTabEvent({ authType: 'jwt' })).toBe(false);
    expect(isOwnTabEvent({ authType: 'api_key', clientId: id })).toBe(false);
  });
});
