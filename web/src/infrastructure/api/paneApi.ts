import {
  Pane,
  PaneConfig,
  PaneInterval,
  PaneRange,
  PaneScopeType,
  PaneViz,
  PaneWidth,
  CreatePaneRequest,
  UpdatePaneRequest,
} from '../../domain/entities/Pane';
import { httpClient } from './httpClient';

// API shapes (snake_case from the Go backend)
interface APIPaneConfig {
  viz: PaneViz;
  dimension: string;
  cross?: string;
  filters?: Record<string, unknown>;
  range?: PaneRange;
  interval: PaneInterval;
}

interface APIPaneResponse {
  id: string;
  account_id: string;
  scope_type: PaneScopeType;
  scope_id: string;
  name: string;
  config: APIPaneConfig;
  pinned: boolean;
  position: number;
  width: PaneWidth;
  created_at: string;
  updated_at: string;
}

interface APICreatePaneRequest {
  scope_type: PaneScopeType;
  scope_id: string;
  name: string;
  config: APIPaneConfig;
  pinned?: boolean;
}

interface APIUpdatePaneRequest {
  name?: string;
  config?: APIPaneConfig;
  pinned?: boolean;
  width?: PaneWidth;
}

// The config fields already share their names with the backend; only the
// optional members need to be dropped when empty so the API sees a clean body.
export const mapPaneConfigToApi = (config: PaneConfig): APIPaneConfig => {
  const api: APIPaneConfig = {
    viz: config.viz,
    dimension: config.dimension,
    interval: config.interval,
  };
  if (config.range) api.range = config.range;
  if (config.cross) api.cross = config.cross;
  if (config.filters) api.filters = config.filters;
  return api;
};

export const mapApiPaneConfigToDomain = (api: APIPaneConfig): PaneConfig => ({
  viz: api.viz,
  dimension: api.dimension,
  cross: api.cross,
  filters: api.filters,
  range: api.range || undefined,
  interval: api.interval,
});

export const mapApiPaneToDomain = (api: APIPaneResponse): Pane => ({
  id: api.id,
  accountId: api.account_id,
  scopeType: api.scope_type,
  scopeId: api.scope_id,
  name: api.name,
  config: mapApiPaneConfigToDomain(api.config),
  pinned: api.pinned,
  position: api.position,
  width: api.width,
  createdAt: api.created_at,
  updatedAt: api.updated_at,
});

export const paneApi = {
  listByTrigger: async (triggerId: string): Promise<Pane[]> => {
    const response = await httpClient.get<APIPaneResponse[]>(`/triggers/${triggerId}/panes`);
    return response.map(mapApiPaneToDomain);
  },

  listByGroup: async (groupId: string): Promise<Pane[]> => {
    const response = await httpClient.get<APIPaneResponse[]>(`/groups/${groupId}/panes`);
    return response.map(mapApiPaneToDomain);
  },

  listPinned: async (): Promise<Pane[]> => {
    const response = await httpClient.get<APIPaneResponse[]>('/panes/pinned');
    return response.map(mapApiPaneToDomain);
  },

  create: async (data: CreatePaneRequest): Promise<Pane> => {
    const body: APICreatePaneRequest = {
      scope_type: data.scopeType,
      scope_id: data.scopeId,
      name: data.name,
      config: mapPaneConfigToApi(data.config),
    };
    if (data.pinned !== undefined) body.pinned = data.pinned;
    const response = await httpClient.post<APIPaneResponse>('/panes', body);
    return mapApiPaneToDomain(response);
  },

  update: async (id: string, data: UpdatePaneRequest): Promise<Pane> => {
    const body: APIUpdatePaneRequest = {};
    if (data.name !== undefined) body.name = data.name;
    if (data.config !== undefined) body.config = mapPaneConfigToApi(data.config);
    if (data.pinned !== undefined) body.pinned = data.pinned;
    if (data.width !== undefined) body.width = data.width;
    const response = await httpClient.patch<APIPaneResponse>(`/panes/${id}`, body);
    return mapApiPaneToDomain(response);
  },

  delete: async (id: string): Promise<void> => {
    await httpClient.delete(`/panes/${id}`);
  },

  reorder: async (
    scopeType: PaneScopeType,
    scopeId: string,
    paneIds: string[],
  ): Promise<Pane[]> => {
    const resource = scopeType === 'trigger' ? 'triggers' : 'groups';
    const response = await httpClient.put<APIPaneResponse[]>(
      `/${resource}/${scopeId}/panes/order`,
      {
        pane_ids: paneIds,
      },
    );
    return response.map(mapApiPaneToDomain);
  },

  pin: async (id: string, pinned?: boolean): Promise<Pane> => {
    const body = pinned === undefined ? {} : { pinned };
    const response = await httpClient.post<APIPaneResponse>(`/panes/${id}/pin`, body);
    return mapApiPaneToDomain(response);
  },
};
