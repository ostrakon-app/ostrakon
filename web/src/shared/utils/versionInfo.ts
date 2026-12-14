import type { SystemInfo, WebBuildInfo } from '../../domain/entities/SystemInfo';
import { REPO_URL } from '../constants/project';

const UNKNOWN = 'unknown';
const RELEASE_TAG = /^v\d+\.\d+\.\d+$/;

export const shortCommit = (commit: string): string =>
  commit === UNKNOWN ? UNKNOWN : commit.slice(0, 7);

// Both builds must be identified to compare them: an unidentified one (local
// dev build) is never reported as a mismatch.
export const commitsMismatch = (webCommit: string, apiCommit: string): boolean =>
  webCommit !== UNKNOWN && apiCommit !== UNKNOWN && webCommit !== apiCommit;

const DEV = 'dev';

// Stale bundle check. Admins get the API commit, compared with the bundle's. Other
// accounts get no commit: fall back to the versions, which a release deploy changes
// too. An unidentified build (dev, unknown) on either side is never a mismatch.
export const buildMismatch = (web: WebBuildInfo, api: SystemInfo): boolean => {
  if (api.commit !== undefined) return commitsMismatch(web.commit, api.commit);
  const identified = (v: string) => v !== DEV && v !== UNKNOWN;
  return identified(web.version) && identified(api.version) && web.version !== api.version;
};

export const migrationNeedsAttention = (migration: SystemInfo['migration']): boolean =>
  migration !== undefined && (migration.dirty || migration.applied !== migration.expected);

// Only tagged releases have a GitHub release page (dev and main-* builds do not).
export const releaseUrl = (version: string): string | null =>
  RELEASE_TAG.test(version) ? `${REPO_URL}/releases/tag/${version}` : null;

export const versionLabel = (build: WebBuildInfo): string =>
  build.version === 'dev' ? `dev · ${shortCommit(build.commit)}` : build.version;

export const formatVersionInfo = (web: WebBuildInfo, api: SystemInfo | undefined): string => {
  const lines = [
    'Web',
    `  version: ${web.version}`,
    `  commit: ${shortCommit(web.commit)}`,
    `  build date: ${web.buildDate}`,
  ];
  if (api) {
    lines.push('API', `  version: ${api.version}`);
    if (api.commit !== undefined) lines.push(`  commit: ${shortCommit(api.commit)}`);
    if (api.buildDate !== undefined) lines.push(`  build date: ${api.buildDate}`);
    if (api.environment !== undefined) lines.push(`  environment: ${api.environment}`);
    if (api.migration) {
      lines.push(
        `  migration: ${api.migration.applied}/${api.migration.expected}${api.migration.dirty ? ' (dirty)' : ''}`,
      );
    }
    if (api.timescaledbVersion) lines.push(`  timescaledb: ${api.timescaledbVersion}`);
  }
  return lines.join('\n');
};
