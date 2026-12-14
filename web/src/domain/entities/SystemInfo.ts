// Build and runtime info reported by GET /system/info - aligned with the API contract

export interface MigrationState {
  applied: number;
  expected: number;
  dirty: boolean;
}

export type Edition = 'community' | 'saas';

export interface SystemInfo {
  version: string;
  // commit, buildDate, environment, migration and timescaledbVersion are only
  // sent to instance admins (plan admin); absent for any other account
  commit?: string;
  buildDate?: string;
  environment?: string;
  edition: Edition;
  // false on a community instance: no plan limits, no quotas, so no plan UI
  plansEnabled: boolean;
  migration?: MigrationState;
  timescaledbVersion?: string; // Absent when the extension is not installed
}

// Identity of the running web bundle, baked in at build time
export interface WebBuildInfo {
  version: string;
  commit: string;
  buildDate: string;
}
