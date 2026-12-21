async function req<T>(path: string, init?: RequestInit): Promise<T> {
  const res = await fetch(path, {
    credentials: 'include',
    headers: { 'Content-Type': 'application/json', ...(init?.headers || {}) },
    ...init,
  });
  const data = await res.json().catch(() => ({}));
  if (!res.ok) throw new Error(data?.error || `Request failed (${res.status})`);
  return data as T;
}

// --- Environments & Flags v2 ---

export interface Environment {
  id: string;
  project_id: string;
  key: string;
  name: string;
  public_write_key: string;
  secret_api_key: string;
  is_default: boolean;
  sort_order: number;
}

export interface FlagVariant {
  key: string;
  name?: string;
  value: unknown;
  payload?: unknown;
  description?: string;
}

export interface FlagCondition {
  source?: string;
  property: string;
  operator: string;
  value: unknown;
}

export interface FlagRuleGroup {
  id?: string;
  description?: string;
  conditions: FlagCondition[];
  or_groups?: FlagCondition[][];
  variant_key?: string;
  weights?: Record<string, number>;
  rollout_bps?: number;
}

export interface FlagOverride {
  attribute: string;
  value: string;
  variant_key: string;
}

export interface FlagPrerequisite {
  flag_key: string;
  variant_key?: string;
}

export interface FlagConfigV2 {
  id?: string;
  flag_id?: string;
  environment_id: string;
  enabled: boolean;
  default_variant_key: string;
  off_variant_key: string;
  default_weights: Record<string, number>;
  rollout_bps: number;
  rules: FlagRuleGroup[];
  overrides: FlagOverride[];
  prerequisites: FlagPrerequisite[];
  schedule?: { at: string; enabled?: boolean; variant_key?: string; rollout_bps?: number; applied?: boolean }[];
  version?: number;
  updated_by?: string;
  updated_at?: string;
}

export interface FeatureFlagV2 {
  id: string;
  project_id: string;
  key: string;
  name: string;
  description: string;
  type: 'boolean' | 'string' | 'number' | 'json';
  tags: string[];
  owner: string;
  is_kill_switch: boolean;
  temporary: boolean;
  expires_at?: string;
  archived_at?: string;
  salt: string;
  hash_attribute: string;
  namespace_id?: string;
  variants: FlagVariant[];
  config?: FlagConfigV2;
  eval_count_7d: number;
  last_eval_at?: string;
  is_stale: boolean;
  created_at: string;
  updated_at: string;
}

export interface FlagSegment {
  id: string;
  project_id: string;
  key: string;
  name: string;
  description: string;
  conditions: FlagCondition[];
  included_ids: string[];
  excluded_ids: string[];
  updated_at: string;
}

export interface FlagRevision {
  id: string;
  version: number;
  snapshot_json: string;
  actor_id: string;
  actor_email?: string;
  reason: string;
  created_at: string;
}

export interface EvalTraceResult {
  flag_key: string;
  flag_type: string;
  enabled: boolean;
  variant: string;
  value: unknown;
  payload?: unknown;
  reason: string;
  bucket_bps: number;
  hash_attribute: string;
  hash_value: string;
  version: number;
  trace?: { stage: string; detail: string; matched: boolean }[];
}

// --- Experiments ---

export interface Namespace {
  id: string;
  key: string;
  name: string;
  description: string;
  allocations: Record<string, [number, number]>;
}

export interface Metric {
  id: string;
  name: string;
  description: string;
  type: 'binomial' | 'count' | 'revenue' | 'continuous' | 'funnel' | 'retention' | 'ratio';
  event_name: string;
  denominator_event?: string;
  property_name?: string;
  window_hours: number;
  direction: 'increase_is_good' | 'decrease_is_good';
  is_guardrail: boolean;
}

export interface Experiment {
  id: string;
  environment_id: string;
  flag_id: string;
  flag_key?: string;
  name: string;
  hypothesis: string;
  status: 'draft' | 'running' | 'paused' | 'concluded';
  hash_attribute: string;
  namespace_id?: string;
  namespace_start_bps: number;
  namespace_end_bps: number;
  traffic_allocation_bps: number;
  variants: { key: string; name: string; is_control: boolean; weight_bps: number }[];
  metrics: { metric_id: string; role: 'primary' | 'secondary' | 'guardrail' }[];
  min_sample_size: number;
  min_days: number;
  significance_level: number;
  auto_stop_on_guardrail: boolean;
  winner_variant?: string;
  started_at?: string;
  ended_at?: string;
}

export interface VariantComparison {
  variant_key: string;
  users: number;
  conversions: number;
  rate_or_mean: number;
  control_rate_or_mean: number;
  relative_lift_pct: number;
  ci_low: number;
  ci_high: number;
  statistic: number;
  p_value: number;
  significant: boolean;
  chance_to_beat_control: number;
  expected_loss: number;
  is_winner: boolean;
  is_harmful: boolean;
}

export interface ExperimentResultsResponse {
  experiment: Experiment;
  health: { total_users: number; multiple_exposed: number; counts_by_variant: Record<string, number>; breakdown_options: string[] };
  srm: { observed: number[]; expected: number[]; chi_squared: number; p_value: number; mismatch: boolean };
  elapsed_days: number;
  peeking_warning?: string;
  metrics: {
    metric: Metric;
    role: string;
    control: VariantComparison;
    variants: VariantComparison[];
    breakdowns?: Record<string, VariantComparison[]>;
    has_warning: boolean;
    warning_text?: string;
  }[];
}

// --- Identity, Analytics v2, Observability ---

export interface Person {
  id: string;
  properties: Record<string, unknown>;
  distinct_ids?: string[];
  first_seen_at: string;
  last_seen_at: string;
}

export interface GroupRecord {
  group_type: string;
  group_key: string;
  properties: Record<string, unknown>;
  updated_at: string;
}

export interface Cohort {
  id: string;
  name: string;
  description: string;
  definition: { match: string; conditions: { kind: string; property?: string; operator?: string; value?: unknown; event?: string; min_count?: number; days?: number }[] };
  member_count: number;
}

export interface ErrorIssue {
  id: string;
  fingerprint: string;
  type: string;
  title: string;
  culprit: string;
  status: 'open' | 'resolved' | 'ignored';
  release: string;
  first_seen_at: string;
  last_seen_at: string;
  occurrences: number;
  affected_users: number;
  flag_correlation?: Record<string, Record<string, number>>;
}

export interface ErrorEvent {
  id: string;
  message: string;
  stack_trace: string;
  distinct_id: string;
  session_id: string;
  replay_id?: string;
  url: string;
  browser: string;
  os: string;
  release: string;
  active_flags: Record<string, unknown>;
  timestamp: string;
}

export interface Survey {
  id: string;
  name: string;
  description: string;
  active: boolean;
  questions: { id: string; type: string; question: string; choices?: string[] }[];
  targeting: { url_contains?: string; event_name?: string; flag_key?: string; flag_variant?: string };
  response_count: number;
}

export interface Webhook {
  id: string;
  name: string;
  url: string;
  format: 'json' | 'slack' | 'discord';
  events: string[];
  enabled: boolean;
  last_status: number;
  last_error?: string;
  last_fired_at?: string;
}

export interface SQLResult {
  columns: string[];
  rows: unknown[][];
  row_count: number;
  truncated: boolean;
  duration_ms: number;
}

export const apiV2 = {
  // Environments & Flags v2
  listEnvironments: (pid: string) => req<{ environments: Environment[] }>(`/api/projects/${pid}/environments`),
  createEnvironment: (pid: string, key: string, name: string) =>
    req<{ environment: Environment }>(`/api/projects/${pid}/environments`, { method: 'POST', body: JSON.stringify({ key, name }) }),
  listFlagsV2: (pid: string, envId: string, archived = false) =>
    req<{ flags: FeatureFlagV2[] }>(`/api/projects/${pid}/v2/flags?env_id=${envId}&archived=${archived}`),
  createFlagV2: (pid: string, payload: Record<string, unknown>) =>
    req<{ flag: FeatureFlagV2 }>(`/api/projects/${pid}/v2/flags`, { method: 'POST', body: JSON.stringify(payload) }),
  updateFlagMetaV2: (pid: string, fid: string, payload: Record<string, unknown>) =>
    req<{ flag: FeatureFlagV2 }>(`/api/projects/${pid}/v2/flags/${fid}`, { method: 'PATCH', body: JSON.stringify(payload) }),
  updateFlagConfigV2: (pid: string, fid: string, envId: string, config: FlagConfigV2, reason = '') =>
    req<{ config: FlagConfigV2; flag: FeatureFlagV2 }>(`/api/projects/${pid}/v2/flags/${fid}/environments/${envId}`, {
      method: 'PUT',
      body: JSON.stringify({ config, reason }),
    }),
  copyFlagConfigV2: (pid: string, fid: string, from_env_id: string, to_env_id: string) =>
    req<{ config: FlagConfigV2 }>(`/api/projects/${pid}/v2/flags/${fid}/copy-config`, {
      method: 'POST',
      body: JSON.stringify({ from_env_id, to_env_id }),
    }),
  deleteFlagV2: (pid: string, fid: string) => req<{ ok: boolean }>(`/api/projects/${pid}/v2/flags/${fid}`, { method: 'DELETE' }),
  listFlagRevisions: (pid: string, fid: string, envId: string) =>
    req<{ revisions: FlagRevision[] }>(`/api/projects/${pid}/v2/flags/${fid}/environments/${envId}/revisions`),
  rollbackFlag: (pid: string, fid: string, envId: string, version: number) =>
    req<{ config: FlagConfigV2 }>(`/api/projects/${pid}/v2/flags/${fid}/environments/${envId}/rollback`, {
      method: 'POST',
      body: JSON.stringify({ version }),
    }),
  playground: (pid: string, payload: { environment_id: string; flag_key?: string; distinct_id: string; properties?: Record<string, unknown> }) =>
    req<{ result?: EvalTraceResult; results?: Record<string, EvalTraceResult> }>(`/api/projects/${pid}/v2/flags/playground`, {
      method: 'POST',
      body: JSON.stringify(payload),
    }),
  listSegments: (pid: string) => req<{ segments: FlagSegment[] }>(`/api/projects/${pid}/segments`),
  createSegment: (pid: string, payload: Partial<FlagSegment>) =>
    req<{ segment: FlagSegment }>(`/api/projects/${pid}/segments`, { method: 'POST', body: JSON.stringify(payload) }),
  deleteSegment: (pid: string, sid: string) => req<{ ok: boolean }>(`/api/projects/${pid}/segments/${sid}`, { method: 'DELETE' }),

  // Experiments
  listNamespaces: (pid: string) => req<{ namespaces: Namespace[] }>(`/api/projects/${pid}/namespaces`),
  createNamespace: (pid: string, payload: { key: string; name: string; description?: string }) =>
    req<{ namespace: Namespace }>(`/api/projects/${pid}/namespaces`, { method: 'POST', body: JSON.stringify(payload) }),
  listMetrics: (pid: string) => req<{ metrics: Metric[] }>(`/api/projects/${pid}/metrics`),
  createMetric: (pid: string, payload: Partial<Metric>) =>
    req<{ metric: Metric }>(`/api/projects/${pid}/metrics`, { method: 'POST', body: JSON.stringify(payload) }),
  deleteMetric: (pid: string, mid: string) => req<{ ok: boolean }>(`/api/projects/${pid}/metrics/${mid}`, { method: 'DELETE' }),
  powerCalc: (pid: string, params: Record<string, string>) =>
    req<{ baseline_rate: number; observed_users_30d: number; per_variant: number; total_required: number; estimated_days: number }>(
      `/api/projects/${pid}/experiments/power?${new URLSearchParams(params).toString()}`
    ),
  listExperiments: (pid: string) => req<{ experiments: Experiment[] }>(`/api/projects/${pid}/experiments`),
  createExperiment: (pid: string, payload: Record<string, unknown>) =>
    req<{ experiment: Experiment }>(`/api/projects/${pid}/experiments`, { method: 'POST', body: JSON.stringify(payload) }),
  experimentAction: (pid: string, eid: string, action: 'start' | 'pause' | 'conclude' | 'ship', body?: Record<string, unknown>) =>
    req<{ experiment: Experiment }>(`/api/projects/${pid}/experiments/${eid}/${action}`, {
      method: 'POST',
      body: JSON.stringify(body || {}),
    }),
  experimentResults: (pid: string, eid: string, breakdown = '') =>
    req<ExperimentResultsResponse>(`/api/projects/${pid}/experiments/${eid}/results${breakdown ? `?breakdown=${encodeURIComponent(breakdown)}` : ''}`),
  deleteExperiment: (pid: string, eid: string) => req<{ ok: boolean }>(`/api/projects/${pid}/experiments/${eid}`, { method: 'DELETE' }),

  // Identity
  listPersons: (pid: string, search = '') =>
    req<{ persons: Person[]; total: number }>(`/api/projects/${pid}/persons?search=${encodeURIComponent(search)}`),
  getPerson: (pid: string, personId: string) =>
    req<{ person: Person; events: { id: string; event_name: string; pathname: string; timestamp: string }[]; flags: Record<string, EvalTraceResult> }>(
      `/api/projects/${pid}/persons/${personId}`
    ),
  listGroups: (pid: string, type = '') =>
    req<{ groups: GroupRecord[]; total: number }>(`/api/projects/${pid}/groups?group_type=${encodeURIComponent(type)}`),
  upsertGroup: (pid: string, payload: { group_type: string; group_key: string; properties: Record<string, unknown> }) =>
    req<{ group: GroupRecord }>(`/api/projects/${pid}/groups`, { method: 'POST', body: JSON.stringify(payload) }),
  listCohorts: (pid: string) => req<{ cohorts: Cohort[] }>(`/api/projects/${pid}/cohorts`),
  createCohort: (pid: string, payload: Partial<Cohort>) =>
    req<{ cohort: Cohort }>(`/api/projects/${pid}/cohorts`, { method: 'POST', body: JSON.stringify(payload) }),
  deleteCohort: (pid: string, cid: string) => req<{ ok: boolean }>(`/api/projects/${pid}/cohorts/${cid}`, { method: 'DELETE' }),

  // Analytics v2 & SQL
  trends: (pid: string, payload: Record<string, unknown>) =>
    req<{ buckets: string[]; series: { name: string; points: Record<string, number>; total: number }[] }>(`/api/projects/${pid}/analytics/trends`, {
      method: 'POST',
      body: JSON.stringify(payload),
    }),
  paths: (pid: string, mode = 'pages', range = '30d') =>
    req<{ mode: string; links: { step: number; source: string; target: string; count: number }[]; nodes: string[] }>(
      `/api/projects/${pid}/analytics/paths?mode=${mode}&range=${range}`
    ),
  stickiness: (pid: string, eventName = '', range = '30d') =>
    req<{ event_name: string; total_users: number; max_days: number; buckets: { days: number; users: number; pct: number }[] }>(
      `/api/projects/${pid}/analytics/stickiness?range=${range}&event_name=${encodeURIComponent(eventName)}`
    ),
  runSQL: (pid: string, query: string) =>
    req<SQLResult>(`/api/projects/${pid}/sql`, { method: 'POST', body: JSON.stringify({ query }) }),
  listDashboards: (pid: string) => req<{ dashboards: { id: string; name: string; description: string }[] }>(`/api/projects/${pid}/dashboards`),
  createDashboard: (pid: string, name: string, description = '') =>
    req<{ dashboard: { id: string; name: string } }>(`/api/projects/${pid}/dashboards`, { method: 'POST', body: JSON.stringify({ name, description }) }),
  listEventMeta: (pid: string) =>
    req<{ events: { event_name: string; description: string; volume_30d: number; verified: boolean; hidden: boolean }[] }>(`/api/projects/${pid}/events/meta`),
  listActions: (pid: string) => req<{ actions: { id: string; name: string; description: string; steps: unknown[] }[] }>(`/api/projects/${pid}/actions`),
  createAction: (pid: string, name: string, description: string, steps: { event_name: string; url_contains?: string }[]) =>
    req<{ action: { id: string; name: string } }>(`/api/projects/${pid}/actions`, { method: 'POST', body: JSON.stringify({ name, description, steps }) }),

  // Observability
  listErrors: (pid: string, status = 'open') => req<{ issues: ErrorIssue[] }>(`/api/projects/${pid}/errors?status=${status}`),
  getError: (pid: string, issueId: string) => req<{ issue: ErrorIssue; events: ErrorEvent[] }>(`/api/projects/${pid}/errors/${issueId}`),
  updateErrorStatus: (pid: string, issueId: string, status: 'open' | 'resolved' | 'ignored') =>
    req<{ ok: boolean }>(`/api/projects/${pid}/errors/${issueId}`, { method: 'PATCH', body: JSON.stringify({ status }) }),
  replayTimeline: (pid: string, replayId: string) =>
    req<{ timeline: { id: string; event_name: string; pathname: string; properties_json: string; timestamp: string }[] }>(
      `/api/projects/${pid}/replays/${replayId}/timeline`
    ),
  listSurveys: (pid: string) => req<{ surveys: Survey[] }>(`/api/projects/${pid}/surveys`),
  createSurvey: (pid: string, payload: Partial<Survey>) =>
    req<{ survey: Survey }>(`/api/projects/${pid}/surveys`, { method: 'POST', body: JSON.stringify(payload) }),
  deleteSurvey: (pid: string, sid: string) => req<{ ok: boolean }>(`/api/projects/${pid}/surveys/${sid}`, { method: 'DELETE' }),
  listSurveyResponses: (pid: string, sid: string) =>
    req<{ responses: { id: string; distinct_id: string; answers: Record<string, unknown>; active_flags: Record<string, unknown>; url: string; created_at: string }[] }>(
      `/api/projects/${pid}/surveys/${sid}/responses`
    ),
  listWebhooks: (pid: string) => req<{ webhooks: Webhook[] }>(`/api/projects/${pid}/webhooks`),
  createWebhook: (pid: string, payload: Partial<Webhook>) =>
    req<{ webhook: Webhook }>(`/api/projects/${pid}/webhooks`, { method: 'POST', body: JSON.stringify(payload) }),
  deleteWebhook: (pid: string, wid: string) => req<{ ok: boolean }>(`/api/projects/${pid}/webhooks/${wid}`, { method: 'DELETE' }),
  testWebhook: (pid: string, wid: string) => req<{ ok: boolean; status: number }>(`/api/projects/${pid}/webhooks/${wid}/test`, { method: 'POST' }),
  backupNow: (orgId: string) => req<{ ok: boolean; path: string }>(`/api/orgs/${orgId}/maintenance/backup`, { method: 'POST' }),
};
