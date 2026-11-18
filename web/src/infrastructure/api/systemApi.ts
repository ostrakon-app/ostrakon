import { SystemInfo } from '../../domain/entities/SystemInfo';
import { httpClient } from './httpClient';

// API response types (snake_case from backend)
interface SystemInfoResponse {
  version: string;
  commit: string;
  build_date: string;
  environment: string;
  migration: {
    applied: number;
    expected: number;
    dirty: boolean;
  };
  timescaledb_version: string;
}

export const mapSystemInfoToDomain = (api: SystemInfoResponse): SystemInfo => ({
  version: api.version,
  commit: api.commit,
  buildDate: api.build_date,
  environment: api.environment,
  migration: {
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
