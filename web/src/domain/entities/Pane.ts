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
  /** What the figures are: absent (or `count`) for events, `sum:<metadata key>` for the sum of a numeric key. */
  measure?: string;
}

/** `sum:<key>` of a numeric metadata key, the value the API takes as `measure`. */
export const sumMeasure = (key: string): string => `sum:${key}`;

/** The key a measure sums, or null for a count. */
export const measureSumKey = (measure: string | undefined): string | null =>
  measure?.startsWith('sum:') && measure.length > 4 ? measure.slice(4) : null;

export interface Pane {
  id: string;
  accountId: string;
  scopeType: PaneScopeType;
  scopeId: string;
  name: string;
  config: PaneConfig;
  /** Display order inside its scope, ascending. */
  position: number;
  width: PaneWidth;
  /** Published on the public page of its (public) trigger: name and whole config included. */
  public: boolean;
  createdAt: string;
  updatedAt: string;
}

/** A public pane as the public page reads it: no owner, scope or timestamps. */
export interface PublicPane {
  id: string;
  name: string;
  config: PaneConfig;
  position: number;
  width: PaneWidth;
}

/**
 * The first key of the config a public pane cannot read, or null when the pane may
 * be public. Mirrors the API rule: server-generated keys (`_` prefix) in the axis,
 * cross axis, measure or filter, and `@country` (it reads `_geo_country`) unless it
 * is an axis of a map, whose data comes from the geo endpoint.
 */
export const publicPaneBlockedKey = (config: PaneConfig): string | null => {
  const isSystemKey = (key: string) => key.startsWith('_');
  for (const key of Object.keys(config.filters ?? {})) {
    if (isSystemKey(key)) return key;
  }
  for (const axis of [config.dimension, config.cross]) {
    if (!axis) continue;
    if (axis === '@country' ? config.viz !== 'map' : isSystemKey(axis)) return axis;
  }
  const sumKey = measureSumKey(config.measure);
  return sumKey !== null && isSystemKey(sumKey) ? sumKey : null;
};

export interface CreatePaneRequest {
  scopeType: PaneScopeType;
  scopeId: string;
  name: string;
  config: PaneConfig;
}

export interface UpdatePaneRequest {
  name?: string;
  config?: PaneConfig;
  width?: PaneWidth;
  public?: boolean;
}
