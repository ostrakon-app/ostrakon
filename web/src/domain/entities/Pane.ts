// Explore pane entity — mirrors the API PaneConfig/Pane DTOs (BEC-88).

export type PaneScopeType = 'trigger' | 'group';

export type PaneViz =
  | 'heatmap'
  | 'punchcard'
  | 'map'
  | 'bars'
  | 'donut'
  | 'cols'
  | 'line'
  | 'table'
  | 'stack';

export type PaneRange = '1h' | '6h' | '24h' | '7d' | '30d';

export type PaneInterval = '1m' | '5m' | '30m' | '1h' | '6h' | '1d';

/** Range → relative `from` value understood by the events API. */
export const PANE_RANGE_TO_FROM: Record<PaneRange, string> = {
  '1h': 'now-1h',
  '6h': 'now-6h',
  '24h': 'now-24h',
  '7d': 'now-168h',
  '30d': 'now-720h',
};

export interface PaneConfig {
  viz: PaneViz;
  dimension: string;
  cross?: string;
  filters?: Record<string, unknown>;
  range: PaneRange;
  interval: PaneInterval;
}

export interface Pane {
  id: string;
  accountId: string;
  scopeType: PaneScopeType;
  scopeId: string;
  name: string;
  config: PaneConfig;
  pinned: boolean;
  createdAt: string;
  updatedAt: string;
}

export interface CreatePaneRequest {
  scopeType: PaneScopeType;
  scopeId: string;
  name: string;
  config: PaneConfig;
  pinned?: boolean;
}

export interface UpdatePaneRequest {
  name?: string;
  config?: PaneConfig;
  pinned?: boolean;
}
