// Explore pane entity — mirrors the API PaneConfig/Pane DTOs (BEC-88).

export type PaneScopeType = 'trigger' | 'group';

/** Share of the Overview row: `half` is one of two columns, `full` spans both. */
export type PaneWidth = 'half' | 'full';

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

/** Window sent to the events API: a relative `from`, or an absolute from/to. */
export interface PaneWindow {
  from: string;
  to?: string;
}

/** A pane with its own range keeps it; otherwise it reads the window of its page. */
export const resolvePaneWindow = (config: PaneConfig, pageWindow?: PaneWindow): PaneWindow =>
  config.range
    ? { from: PANE_RANGE_TO_FROM[config.range] }
    : (pageWindow ?? { from: PANE_RANGE_TO_FROM['24h'] });

export interface PaneConfig {
  viz: PaneViz;
  dimension: string;
  cross?: string;
  filters?: Record<string, unknown>;
  /** Explicit override of the page range; absent means the pane follows the page. */
  range?: PaneRange;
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
  /** Display order inside its scope, ascending. */
  position: number;
  width: PaneWidth;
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
  width?: PaneWidth;
}
