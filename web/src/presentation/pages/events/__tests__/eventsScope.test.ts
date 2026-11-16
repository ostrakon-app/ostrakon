import { resolveEventsScope } from '../eventsScope';

describe('resolveEventsScope', () => {
  it('maps the All workspace to scope=all, not owner=all', () => {
    expect(resolveEventsScope(null, 'all')).toEqual({ scope: 'all' });
  });

  it('maps Personal to owner=personal', () => {
    expect(resolveEventsScope(null, 'personal')).toEqual({ owner: 'personal' });
  });

  it('maps an organization to owner=tenant:<id>', () => {
    expect(resolveEventsScope(null, 'org-1')).toEqual({ owner: 'tenant:org-1' });
  });

  it.each(['all', 'personal', 'org-1'])('lets a trigger selection win over %s', (workspace) => {
    expect(resolveEventsScope('t1', workspace)).toEqual({ triggerIds: ['t1'] });
  });
});
