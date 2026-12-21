import { useCallback, useEffect, useMemo, useRef, useState } from 'react';
import { useSearchParams } from 'react-router-dom';
import type { ChartDisplay, Insight, InsightKind, PropertyFilter, TrendSeries, TrendsRequest } from '@/lib/api';

// What each kind of insight asks for. A saved insight's query_config is the
// same object, so a link, a tile and the form on screen all speak it.

export interface TrendsConfig {
  series: TrendSeries[];
  formulas: string[];
  breakdown: string;
  /** Empty follows the date range. */
  interval: TrendsRequest['interval'] | '';
  display: ChartDisplay;
  filters: PropertyFilter[];
  filter_test_accounts: boolean;
  compare_to_previous: boolean;
}

export interface FunnelConfig {
  steps: string[];
  window_seconds: number;
  order_mode: 'strict' | 'any';
  breakdown: string;
  cohort_id: string;
  filters: PropertyFilter[];
  group_type: string;
  filter_test_accounts: boolean;
}

export interface RetentionConfig {
  /** Retention needs weeks of data, so it has dates of its own. */
  range: string;
  granularity: 'day' | 'week' | 'month';
  periods: number;
  start_event: string;
  return_event: string;
  cohort_id: string;
  group_type: string;
  filter_test_accounts: boolean;
}

export interface PathsConfig {
  mode: 'pages' | 'events';
  max_steps: number;
}

export interface StickinessConfig {
  event_name: string;
}

export interface SQLConfig {
  query: string;
}

export interface Configs {
  trends: TrendsConfig;
  funnel: FunnelConfig;
  retention: RetentionConfig;
  paths: PathsConfig;
  stickiness: StickinessConfig;
  sql: SQLConfig;
}

export const DEFAULTS: Configs = {
  trends: {
    series: [{ event: '$pageview', math: 'unique_users' }],
    formulas: [],
    breakdown: '',
    interval: '',
    display: 'line',
    filters: [],
    filter_test_accounts: true,
    compare_to_previous: false,
  },
  funnel: {
    steps: [],
    window_seconds: 0,
    order_mode: 'strict',
    breakdown: '',
    cohort_id: '',
    filters: [],
    group_type: '',
    filter_test_accounts: true,
  },
  retention: {
    range: '90d',
    granularity: 'week',
    periods: 8,
    start_event: '',
    return_event: '',
    cohort_id: '',
    group_type: '',
    filter_test_accounts: true,
  },
  paths: { mode: 'pages', max_steps: 4 },
  stickiness: { event_name: '' },
  sql: {
    query: `SELECT event_name, COUNT(*) AS events, COUNT(DISTINCT distinct_id) AS people
FROM events
WHERE timestamp > (unixepoch() - 7 * 86400) * 1000
GROUP BY event_name
ORDER BY events DESC
LIMIT 20`,
  },
};

export const KIND_NAMES: Record<InsightKind, string> = {
  trends: 'Trends',
  funnel: 'Funnel',
  retention: 'Retention',
  paths: 'Paths',
  stickiness: 'Stickiness',
  sql: 'SQL',
};

function parse<T extends object>(raw: string | null, defaults: T): T {
  if (!raw) return defaults;
  try {
    const v = JSON.parse(raw);
    return v && typeof v === 'object' && !Array.isArray(v) ? { ...defaults, ...v } : defaults;
  } catch {
    return defaults;
  }
}

/** Only what differs from the defaults goes in the address. */
function encode<T extends object>(config: T, defaults: T): string {
  const diff: Record<string, unknown> = {};
  for (const [k, v] of Object.entries(config)) {
    if (JSON.stringify(v) !== JSON.stringify(defaults[k as keyof T])) diff[k] = v;
  }
  return Object.keys(diff).length ? JSON.stringify(diff) : '';
}

/**
 * The form's config, kept in the address as `q`. `config` changes at once;
 * `settled` is the address, which follows after a pause in typing, so queries
 * run on that. With `manual`, only commit() moves it.
 */
export function useInsightConfig<T extends object>(defaults: T, manual = false) {
  const [params, setParams] = useSearchParams();
  const raw = params.get('q') ?? '';
  const settled = useMemo(() => parse(raw, defaults), [raw, defaults]);
  const [config, setConfig] = useState(settled);
  const written = useRef(raw);
  const timer = useRef<ReturnType<typeof setTimeout>>(undefined);
  const latest = useRef(config);

  useEffect(() => {
    if (raw === written.current) return;
    // The back button, or a link to another insight.
    written.current = raw;
    clearTimeout(timer.current);
    latest.current = settled;
    setConfig(settled);
  }, [raw, settled]);
  useEffect(() => () => clearTimeout(timer.current), []);

  const setParamsRef = useRef(setParams);
  setParamsRef.current = setParams;

  const commit = useCallback(() => {
    clearTimeout(timer.current);
    const q = encode(latest.current, defaults);
    if (q === written.current) return;
    written.current = q;
    setParamsRef.current(
      (prev) => {
        const next = new URLSearchParams(prev);
        if (q) next.set('q', q);
        else next.delete('q');
        return next;
      },
      { replace: true }
    );
  }, [defaults]);

  const update = useCallback(
    (patch: Partial<T>) => {
      latest.current = { ...latest.current, ...patch };
      setConfig(latest.current);
      clearTimeout(timer.current);
      if (!manual) timer.current = setTimeout(commit, 350);
    },
    [commit, manual]
  );

  return { config, settled, update, commit };
}

export const activeFilters = (filters: PropertyFilter[]) =>
  filters.filter((f) =>
    f.source === 'cohort'
      ? String(f.value ?? '').trim()
      : f.property.trim() && (f.operator === 'exists' || f.operator === 'not_exists' || String(f.value ?? '').trim())
  );

const AUTO_INTERVAL: Record<string, TrendsRequest['interval']> = { '24h': 'hour', '90d': 'week', '12m': 'month' };

export function trendsRequest(c: TrendsConfig, range: string): TrendsRequest {
  return {
    ...c,
    range,
    interval: c.interval || AUTO_INTERVAL[range] || 'day',
    series: c.series.filter((s) => s.event.trim()),
    formulas: c.formulas.map((f) => f.trim()).filter(Boolean),
    breakdown: c.breakdown.trim() || undefined,
    breakdown_limit: 25,
    filters: activeFilters(c.filters),
  };
}

export function funnelRequest(c: FunnelConfig, range: string) {
  return { ...c, range, steps: c.steps.map((s) => s.trim()).filter(Boolean), filters: activeFilters(c.filters) };
}

/** The page of a saved insight, opened for editing. `range` wins over its own. */
export function insightPage(insight: Insight, range = ''): string {
  const base = DEFAULTS[insight.kind];
  // What the saved query leaves out is off on the server, whatever the form's default.
  const full: Record<string, unknown> = {
    ...base,
    ...('filter_test_accounts' in base ? { filter_test_accounts: false } : {}),
    ...insight.query_config,
  };
  const saved = String(full.range ?? '30d');
  if (insight.kind !== 'retention') delete full.range;
  else if (range) full.range = range;
  const q = encode(full, base as unknown as Record<string, unknown>);
  const params = new URLSearchParams({ range: range || saved });
  if (q) params.set('q', q);
  if (insight.dashboard_id) {
    params.set('edit', insight.id);
    params.set('dashboard', insight.dashboard_id);
  }
  return `insights/${insight.kind}?${params}`;
}

export { eventLabel } from '@/lib/activity';

/** A first funnel worth reading: from a visit to the steps of signing up and
 *  paying, or else to what people do most. */
export function defaultFunnel(names: string[]): string[] {
  const custom = names.filter((n) => !n.startsWith('$'));
  const milestones = [
    /sign_?up.*(start|begin|view)/i,
    /sign_?up.*(complet|success|finish)|signed_?up|^sign_?up$|register|account_created/i,
    /subscri|purchas|paid|payment|order_/i,
  ].flatMap((re) => custom.find((n) => re.test(n)) ?? []);
  const steps = [...new Set(milestones)];
  if (steps.length < 2) for (const n of custom) if (steps.length < 2 && !steps.includes(n)) steps.push(n);
  if (names.includes('$pageview')) steps.unshift('$pageview');
  for (const n of names) if (steps.length < 2 && !steps.includes(n)) steps.push(n);
  while (steps.length < 2) steps.push('');
  return steps;
}
