import { describe, it, expect } from 'vitest';
import { mapBatchEventToDomain, mapEventToDomain } from '../sseClient';
import type { SSEBatchEventData, SSEEventData } from '@/domain/entities/SSEEvent';

// Payloads copied from what the Go SSE handler writes on the wire (snake_case).
// They are deliberately literals instead of objects built from the domain
// types: renaming a JSON field server-side must break this test rather than
// silently empty the dashboard stream.
const singleEventPayload = {
  type: 'event',
  trigger_id: 'trigger-1',
  event_time: '2026-11-15T13:30:00Z',
  metadata: { host: 'nas' },
  source: { type: 'authenticated', account_id: 'account-1', auth_type: 'jwt' },
} as unknown as SSEEventData;

const batchEventPayload = {
  id: 'batch-1',
  type: 'batch_event',
  trigger_id: 'trigger-1',
  event_count: 3,
  event_time: '2026-11-15T13:31:00Z',
  source: { type: 'authenticated', account_id: 'account-1', auth_type: 'jwt' },
} as unknown as SSEBatchEventData;

describe('mapEventToDomain', () => {
  it('maps the server snake_case payload to a TriggerEvent', () => {
    expect(mapEventToDomain(singleEventPayload)).toEqual({
      triggerId: 'trigger-1',
      eventTime: '2026-11-15T13:30:00Z',
      metadata: { host: 'nas' },
      source: {
        type: 'authenticated',
        accountId: 'account-1',
        authType: 'jwt',
      },
    });
  });
});

describe('mapBatchEventToDomain', () => {
  it('maps the server snake_case payload to a TriggerBatchEvent', () => {
    expect(mapBatchEventToDomain(batchEventPayload)).toEqual({
      id: 'batch-1',
      triggerId: 'trigger-1',
      eventCount: 3,
      eventTime: '2026-11-15T13:31:00Z',
      source: {
        type: 'authenticated',
        accountId: 'account-1',
        authType: 'jwt',
      },
    });
  });

  it('keeps the latest event time so the dashboard LAST column stays accurate', () => {
    const mapped = mapBatchEventToDomain(batchEventPayload);

    expect(mapped.eventTime).toBe('2026-11-15T13:31:00Z');
    expect(mapped.triggerId).toBe('trigger-1');
  });
});
