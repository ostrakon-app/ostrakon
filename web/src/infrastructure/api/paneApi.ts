import {
  Pane,
  PaneConfig,
  PaneInterval,
  PaneRange,
  PaneScopeType,
  PaneViz,
  PaneWidth,
  PublicPane,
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
  measure?: string;
}

interface APIPaneResponse {
  id: string;
  account_id: string;
  scope_type: PaneScopeType;
  scope_id: string;
  name: string;
  config: APIPaneConfig;
  position: number;
  width: PaneWidth;
  public: boolean;
  created_at: string;
  updated_at: string;
}

interface APICreatePaneRequest {
  scope_type: PaneScopeType;
  scope_id: string;
  name: string;
  config: APIPaneConfig;
}

interface APIUpdatePaneRequest {
  name?: string;
  config?: APIPaneConfig;
  width?: PaneWidth;
  public?: boolean;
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
  if (config.measure) api.measure = config.measure;
  return api;
};

export const mapApiPaneConfigToDomain = (api: APIPaneConfig): PaneConfig => ({
  viz: api.viz,
  dimension: api.dimension,
  cross: api.cross,
  filters: api.filters,
  range: api.range || undefined,
  interval: api.interval,
  measure: api.measure || undefined,
});

export const mapApiPaneToDomain = (api: APIPaneResponse): Pane => ({
  id: api.id,
  accountId: api.account_id,
  scopeType: api.scope_type,
  scopeId: api.scope_id,
  name: api.name,
  config: mapApiPaneConfigToDomain(api.config),
  position: api.position,
  width: api.width,
  public: api.public ?? false,
  createdAt: api.created_at,
  updatedAt: api.updated_at,
});

// A public pane as GET /public/triggers/:id/panes lists it.
export interface APIPublicPaneResponse {
  id: string;
  name: string;
  config: APIPaneConfig;
  position: number;
  width: PaneWidth;
}

export const mapApiPublicPaneToDomain = (api: APIPublicPaneResponse): PublicPane => ({
  id: api.id,
  name: api.name,
  config: mapApiPaneConfigToDomain(api.config),
  position: api.position,
  width: api.width,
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

  listByAccount: async (): Promise<Pane[]> => {
    const response = await httpClient.get<APIPaneResponse[]>('/panes');
    return response.map(mapApiPaneToDomain);
  },

  create: async (data: CreatePaneRequest): Promise<Pane> => {
    const body: APICreatePaneRequest = {
      scope_type: data.scopeType,
      scope_id: data.scopeId,
      name: data.name,
      config: mapPaneConfigToApi(data.config),
    };
    const response = await httpClient.post<APIPaneResponse>('/panes', body);
    return mapApiPaneToDomain(response);
  },

  update: async (id: string, data: UpdatePaneRequest): Promise<Pane> => {
    const body: APIUpdatePaneRequest = {};
    if (data.name !== undefined) body.name = data.name;
    if (data.config !== undefined) body.config = mapPaneConfigToApi(data.config);
    if (data.width !== undefined) body.width = data.width;
    if (data.public !== undefined) body.public = data.public;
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
};
