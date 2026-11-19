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

export const migrationNeedsAttention = (migration: SystemInfo['migration']): boolean =>
  migration.dirty || migration.applied !== migration.expected;

// Only tagged releases have a GitHub release page (dev and main-* builds do not).
export const releaseUrl = (version: string): string | null =>
  RELEASE_TAG.test(version) ? `${REPO_URL}/releases/tag/${version}` : null;

const BCTL_TARGETS = ['linux/amd64', 'linux/arm64', 'darwin/amd64', 'darwin/arm64'];

// bctl archives served by this site (/bctl/<version>/, same release as the running
// build). Only tagged builds ship them: dev and main-* builds have none.
export const bctlDownloads = (version: string, origin: string): { label: string; url: string }[] | null => {
  if (!RELEASE_TAG.test(version)) return null;
  const base = `${origin}/bctl/${version}`;
  return [
    ...BCTL_TARGETS.map((target) => ({
      label: target,
      url: `${base}/bctl_${version}_${target.replace('/', '_')}.tar.gz`,
    })),
    { label: 'SHA256SUMS', url: `${base}/SHA256SUMS` },
  ];
};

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
    lines.push(
      'API',
      `  version: ${api.version}`,
      `  commit: ${shortCommit(api.commit)}`,
      `  build date: ${api.buildDate}`,
      `  environment: ${api.environment}`,
      `  migration: ${api.migration.applied}/${api.migration.expected}${api.migration.dirty ? ' (dirty)' : ''}`,
    );
    if (api.timescaledbVersion) lines.push(`  timescaledb: ${api.timescaledbVersion}`);
  }
  return lines.join('\n');
};
