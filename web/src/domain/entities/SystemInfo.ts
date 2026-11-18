// Build and runtime info reported by GET /system/info - aligned with the API contract

export interface MigrationState {
  applied: number;
  expected: number;
  dirty: boolean;
}

export interface SystemInfo {
  version: string;
  commit: string;
  buildDate: string;
  environment: string;
  migration: MigrationState;
  timescaledbVersion: string; // Empty when the extension is not installed
}

// Identity of the running web bundle, baked in at build time
export interface WebBuildInfo {
  version: string;
  commit: string;
  buildDate: string;
}
