import type { SystemInfo } from '@/domain/entities/SystemInfo';
import {
  commitsMismatch,
  formatVersionInfo,
  migrationNeedsAttention,
  releaseUrl,
  shortCommit,
  versionLabel,
} from '../versionInfo';

const api: SystemInfo = {
  version: 'v0.6.1',
  commit: 'abcdef1234567890',
  buildDate: '2026-11-18T10:00:00Z',
  environment: 'prod',
  edition: 'saas',
  plansEnabled: true,
  migration: { applied: 13, expected: 13, dirty: false },
  timescaledbVersion: '2.24.0',
};

describe('versionInfo', () => {
  it('shortens commits to 7 chars and keeps unknown', () => {
    expect(shortCommit('abcdef1234567890')).toBe('abcdef1');
    expect(shortCommit('unknown')).toBe('unknown');
  });

  it('flags a mismatch only when both commits are known and differ', () => {
    expect(commitsMismatch('aaa', 'bbb')).toBe(true);
    expect(commitsMismatch('aaa', 'aaa')).toBe(false);
    expect(commitsMismatch('unknown', 'bbb')).toBe(false);
    expect(commitsMismatch('aaa', 'unknown')).toBe(false);
    expect(commitsMismatch('aaa', undefined)).toBe(false);
  });

  it('flags migrations that are dirty or behind', () => {
    expect(migrationNeedsAttention({ applied: 13, expected: 13, dirty: false })).toBe(false);
    expect(migrationNeedsAttention({ applied: 12, expected: 13, dirty: false })).toBe(true);
    expect(migrationNeedsAttention({ applied: 13, expected: 13, dirty: true })).toBe(true);
    expect(migrationNeedsAttention(undefined)).toBe(false);
  });

  it('builds a release url for tags only', () => {
    expect(releaseUrl('v0.6.1')).toBe('https://github.com/ostrakon-app/ostrakon/releases/tag/v0.6.1');
    expect(releaseUrl('dev')).toBeNull();
    expect(releaseUrl('main-abc1234')).toBeNull();
  });

  it('labels dev builds with the short commit', () => {
    expect(versionLabel({ version: 'dev', commit: 'abcdef1234567890', buildDate: 'x' })).toBe('dev · abcdef1');
    expect(versionLabel({ version: 'v0.6.1', commit: 'abcdef1234567890', buildDate: 'x' })).toBe('v0.6.1');
  });

  it('formats plain text, hiding an empty timescaledb version', () => {
    const web = { version: 'v0.6.1', commit: 'abcdef1234567890', buildDate: 'd' };
    expect(formatVersionInfo(web, api)).toContain('timescaledb: 2.24.0');
    expect(formatVersionInfo(web, { ...api, timescaledbVersion: '' })).not.toContain('timescaledb');
    expect(formatVersionInfo(web, undefined)).not.toContain('API');
    expect(formatVersionInfo(web, { version: 'v0.6.1', edition: 'saas', plansEnabled: true })).toBe(
      ['Web', '  version: v0.6.1', '  commit: abcdef1', '  build date: d', 'API', '  version: v0.6.1'].join('\n'),
    );
  });
});
