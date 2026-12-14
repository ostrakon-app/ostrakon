import { Edition, SystemInfo } from '../../domain/entities/SystemInfo';
import { httpClient } from './httpClient';

// API response types (snake_case from backend)
interface SystemInfoResponse {
  version: string;
  // Instance admin only: absent for any other account.
  commit?: string;
  build_date?: string;
  environment?: string;
  // Absent from an API older than the editions: that one always had plans.
  edition?: Edition;
  plans_enabled?: boolean;
  migration?: {
    applied: number;
    expected: number;
    dirty: boolean;
  };
  timescaledb_version?: string;
}

export const mapSystemInfoToDomain = (api: SystemInfoResponse): SystemInfo => ({
  version: api.version,
  commit: api.commit,
  buildDate: api.build_date,
  environment: api.environment,
  edition: api.edition ?? 'saas',
  plansEnabled: api.plans_enabled ?? true,
  migration: api.migration && {
    applied: api.migration.applied,
    expected: api.migration.expected,
    dirty: api.migration.dirty,
  },
  timescaledbVersion: api.timescaledb_version,
});

export const systemApi = {
  info: async (): Promise<SystemInfo> => {
    const response = await httpClient.get<SystemInfoResponse>('/system/info');
    return mapSystemInfoToDomain(response);
  },
};
