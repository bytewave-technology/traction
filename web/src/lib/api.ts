export interface User {
  id: string;
  email: string;
  name: string;
  created_at: string;
}

export interface Organization {
  id: string;
  name: string;
  slug: string;
  owner_id: string;
  plan_tier: 'free' | 'pro' | 'team' | 'enterprise';
  monthly_event_limit: number;
  monthly_replay_limit: number;
  stripe_customer_id?: string;
  stripe_subscription_id?: string;
  subscription_status: string;
  created_at: string;
  role?: 'owner' | 'admin' | 'member' | 'viewer';
}

export interface OrganizationMember {
  organization_id: string;
  user_id: string;
  email: string;
  name: string;
  role: 'owner' | 'admin' | 'member' | 'viewer';
  created_at: string;
}

export interface Project {
  id: string;
  organization_id: string;
  name: string;
  public_write_key: string;
  secret_api_key: string;
  replay_enabled: boolean;
  allowed_domains: string;
  /** Filled with sample data; it takes no events. */
  is_demo?: boolean;
  created_at: string;
}

export interface EventRecord {
  id: string;
  project_id: string;
  event_name: string;
  distinct_id: string;
  session_id: string;
  url: string;
  pathname: string;
  referrer: string;
  utm_source: string;
  utm_medium: string;
  utm_campaign: string;
  device_type: string;
  browser: string;
  os: string;
  country: string;
  properties_json: string;
  timestamp: string;
}

export interface WebKPIs {
  unique_visitors: number;
  pageviews: number;
  total_events: number;
  bounce_rate: number;
  avg_session_seconds: number;
  visitors_delta_pct: number;
  pageviews_delta_pct: number;
  bounce_rate_delta_pct: number;
  avg_session_delta_pct: number;
  /** False when the previous period is empty, so the deltas mean nothing. */
  has_previous: boolean;
}

/** The breakdowns of web analytics, which are also what it filters on. */
export type WebField = 'page' | 'referrer' | 'utm_source' | 'device' | 'browser' | 'os' | 'country' | 'event';

export interface TimeBucket {
  timestamp: string;
  visitors: number;
  pageviews: number;
  events: number;
}

export interface BreakdownItem {
  name: string;
  count: number;
  visitors: number;
  percentage: number;
}

export interface WebAnalyticsReport {
  kpis: WebKPIs;
  timeseries: TimeBucket[];
  top_pages: BreakdownItem[];
  referrers: BreakdownItem[];
  utm_sources: BreakdownItem[];
  devices: BreakdownItem[];
  browsers: BreakdownItem[];
  os: BreakdownItem[];
  countries: BreakdownItem[];
  top_events: BreakdownItem[];
  /** The buckets of the period before, one for each of timeseries. */
  previous: TimeBucket[];
  live_visitors: number;
}

export interface FunnelStepResult {
  step_index: number;
  event_name: string;
  users_count: number;
  conversion_rate: number;
  step_conversion: number;
  drop_off_rate: number;
  median_time_seconds: number;
}

export interface FunnelReport {
  steps: FunnelStepResult[];
  overall_conversion: number;
}

export interface FunnelBreakdownReport {
  overall: FunnelReport;
  breakdowns?: Record<string, FunnelReport>;
  drop_off_sessions?: Record<number, string[]>;
}

export interface RetentionCohort {
  cohort_week: string;
  cohort_size: number;
  retention: number[];
  counts: number[];
}

export interface RetentionReport {
  weeks: number;
  cohorts: RetentionCohort[];
}

export interface ReplayItem {
  id: string;
  project_id: string;
  session_id: string;
  distinct_id: string;
  started_at: string;
  ended_at: string;
  duration_ms: number;
  events_count: number;
  has_errors: boolean;
  created_at: string;
}

export interface UsageMonthly {
  organization_id: string;
  year_month: string;
  events_count: number;
  replays_count: number;
}

export interface OrgUsageResponse {
  organization: Organization;
  usage: UsageMonthly;
  project_count: number;
  project_limit: number;
  retention_days: number;
  self_hosted: boolean;
  stripe_configured: boolean;
}

export interface PlanInfo {
  id: string;
  name: string;
  price_monthly: number;
  price_yearly: number;
  monthly_event_limit: number;
  monthly_replay_limit: number;
  project_limit: number;
  retention_days: number;
  features: string[];
}

export interface ManagedProxy {
  id: string;
  organization_id: string;
  domain: string;
  target_cname: string;
  status: 'waiting_for_dns' | 'active' | 'error';
  last_error?: string;
  verified_at?: string;
  created_at: string;
}

export interface ProxyVerificationResult {
  verified: boolean;
  expected_target: string;
  resolved_cname?: string;
  resolved_ips?: string[];
  message: string;
}

// --- Environments & Flags ---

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

export interface FlagConfig {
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

export interface FeatureFlag {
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
  config?: FlagConfig;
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
  health: { total_users: number; multiple_exposed: number; counts_by_variant: Record<string, number>; exposures_by_day: Record<string, Record<string, number>>; breakdown_options: string[] };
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

// --- Identity, Product Analytics, Observability ---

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

export interface ErrorFrame {
  filename: string;
  function: string;
  line: number;
  col: number;
}

export interface ErrorEvent {
  id: string;
  message: string;
  stack_trace: string;
  frames?: ErrorFrame[];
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

export interface SourceMapRecord {
  id: string;
  project_id: string;
  release: string;
  filename: string;
  size_bytes: number;
  created_at: string;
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

/** One step of access to a part of the product. Each includes the ones before. */
export interface AgentLevel {
  action: string;
  description: string;
  role: Role;
  sensitive: boolean;
}

export interface AgentResource {
  key: string;
  title: string;
  group: string;
  levels: AgentLevel[];
  /** About the organization: out of reach of an agent limited to some projects. */
  org_wide: boolean;
}

export interface AgentPreset {
  key: string;
  title: string;
  description: string;
  scopes: string[];
}

export type AgentPolicy = 'full' | 'read_only' | 'off';
export type Role = OrganizationMember['role'];

/** An app connected through the browser, or a token someone made. */
export interface Agent {
  id: string;
  user_id: string;
  user_email: string;
  user_name: string;
  kind: 'oauth' | 'token';
  name: string;
  scopes: string[];
  /** Empty: every project, the future ones too. */
  project_ids: string[] | null;
  token_hint?: string;
  created_at: string;
  expires_at?: string;
  last_used_at?: string;
}

export interface AgentActivity {
  id: string;
  grant_id: string;
  grant_name: string;
  user_email: string;
  project_name?: string;
  tool: string;
  access: 'read' | 'write' | 'destructive';
  arguments: string;
  status: 'ok' | 'error' | 'denied' | 'waiting' | 'declined';
  message?: string;
  duration_ms: number;
  created_at: string;
}

export interface AgentsInfo {
  agents: Agent[];
  policy: AgentPolicy;
  role: Role;
  /** Address of the MCP server. */
  url: string;
  resources: AgentResource[];
  presets: AgentPreset[];
}

export interface ConnectInfo {
  client: { name: string; verified_host: string; returns_to: string; on_this_computer: boolean };
  scopes: string[];
  organizations: { id: string; name: string; role: Role; policy: AgentPolicy; projects: { id: string; name: string }[] }[];
  resources: AgentResource[];
  presets: AgentPreset[];
}

export interface Webhook {
  id: string;
  name: string;
  url: string;
  format: 'json' | 'slack' | 'discord';
  events: string[];
  enabled: boolean;
  /** Signs the JSON format. Sent when creating one. */
  secret?: string;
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

// --- Insights: trends, dashboards, saved queries ---

export type FilterSource = 'event' | 'person' | 'group' | 'cohort';
export type FilterOperator =
  | 'equals' | 'not_equals' | 'contains' | 'not_contains' | 'regex' | 'not_regex'
  | 'gt' | 'gte' | 'lt' | 'lte' | 'exists' | 'not_exists' | 'in' | 'not_in';

export interface PropertyFilter {
  source?: FilterSource;
  property: string;
  operator: FilterOperator;
  value?: unknown;
  group_type?: string;
}

export type TrendMath = 'total' | 'unique_users' | 'unique_groups' | 'unique_sessions' | 'sum' | 'avg' | 'min' | 'max';

export interface TrendSeries {
  event: string;
  name?: string;
  math: TrendMath;
  math_property?: string;
  math_group_type?: string;
  filters?: PropertyFilter[];
}

export type ChartDisplay = 'line' | 'bar' | 'number' | 'table';

export interface TrendsRequest {
  range: string;
  interval: 'hour' | 'day' | 'week' | 'month';
  series: TrendSeries[];
  formulas?: string[];
  breakdown?: string;
  breakdown_limit?: number;
  filters?: PropertyFilter[];
  filter_test_accounts?: boolean;
  compare_to_previous?: boolean;
  /** How a saved insight is drawn; the server ignores it. */
  display?: ChartDisplay;
}

export interface TrendSeriesResult {
  label: string;
  name: string;
  event?: string;
  math?: string;
  breakdown_value?: string;
  is_formula?: boolean;
  compare?: 'previous';
  points: Record<string, number>;
  total: number;
}

export interface TrendsReport {
  buckets: string[];
  series: TrendSeriesResult[];
}

export interface GroupType {
  group_type: string;
  group_index: number;
}

export type InsightKind = 'trends' | 'funnel' | 'retention' | 'paths' | 'stickiness' | 'sql';

export interface Insight {
  id: string;
  dashboard_id?: string;
  name: string;
  description: string;
  kind: InsightKind;
  query_config: Record<string, unknown>;
  col_span: number;
  sort_order: number;
}

export interface Dashboard {
  id: string;
  name: string;
  description: string;
  pinned: boolean;
  insights?: Insight[];
  created_at: string;
}

export interface PathCleaningRule {
  regex: string;
  alias: string;
}

export interface ProjectSettings {
  persistence_mode: 'cookieless' | 'localStorage';
  ignored_ips: string;
  autocapture: boolean;
  replay_sample_rate: number;
  replay_errors_only: boolean;
  mask_text_selectors: string;
  block_selectors: string;
  capture_console: boolean;
  capture_network: boolean;
  retention_days: number;
  /** An IANA name, such as America/Sao_Paulo. */
  timezone: string;
  week_start: 'monday' | 'sunday';
  test_account_filters: PropertyFilter[];
  path_cleaning_rules: PathCleaningRule[];
}

export class ApiError extends Error {
  status: number;
  constructor(status: number, message: string) {
    super(message);
    this.status = status;
  }
}

async function request<T>(path: string, init?: RequestInit): Promise<T> {
  const res = await fetch(path, {
    credentials: 'include',
    headers: {
      'Content-Type': 'application/json',
      ...(init?.headers || {}),
    },
    ...init,
  });

  const data = await res.json().catch(() => ({}));
  if (!res.ok) {
    throw new ApiError(res.status, data?.error || `Request failed (${res.status})`);
  }
  return data as T;
}

export const api = {
  // Auth
  me: () =>
    request<{
      user: User;
      organizations: Organization[];
      self_hosted: boolean;
      stripe_configured: boolean;
    }>('/api/auth/me'),

  signup: (payload: {
    email: string;
    password: string;
    name: string;
    org_name?: string;
    project_name?: string;
  }) =>
    request<{
      user: User;
      organizations: Organization[];
      default_project: Project;
      self_hosted: boolean;
      stripe_configured: boolean;
    }>('/api/auth/signup', { method: 'POST', body: JSON.stringify(payload) }),

  login: (payload: { email: string; password: string }) =>
    request<{
      user: User;
      organizations: Organization[];
      self_hosted: boolean;
      stripe_configured: boolean;
    }>('/api/auth/login', { method: 'POST', body: JSON.stringify(payload) }),

  logout: () => request<{ ok: boolean }>('/api/auth/logout', { method: 'POST' }),

  // Orgs & RBAC
  listOrgs: () => request<{ organizations: Organization[] }>('/api/orgs'),
  createOrg: (name: string) =>
    request<{ organization: Organization; project: Project }>('/api/orgs', {
      method: 'POST',
      body: JSON.stringify({ name }),
    }),
  getOrgUsage: (orgId: string) => request<OrgUsageResponse>(`/api/orgs/${orgId}/usage`),
  listMembers: (orgId: string) =>
    request<{ members: OrganizationMember[] }>(`/api/orgs/${orgId}/members`),
  addMember: (orgId: string, email: string, role: string) =>
    request<{ members: OrganizationMember[] }>(`/api/orgs/${orgId}/members`, {
      method: 'POST',
      body: JSON.stringify({ email, role }),
    }),
  removeMember: (orgId: string, userId: string) =>
    request<{ ok: boolean }>(`/api/orgs/${orgId}/members/${userId}`, { method: 'DELETE' }),

  // Projects
  listProjects: (orgId: string) =>
    request<{ projects: Project[] }>(`/api/orgs/${orgId}/projects`),
  createProject: (orgId: string, payload: { name: string; replay_enabled?: boolean; allowed_domains?: string }) =>
    request<{ project: Project }>(`/api/orgs/${orgId}/projects`, {
      method: 'POST',
      body: JSON.stringify(payload),
    }),
  createDemoProject: (orgId: string) =>
    request<{ project: Project }>(`/api/orgs/${orgId}/demo-project`, { method: 'POST' }),
  updateProject: (
    projectId: string,
    payload: { name?: string; replay_enabled?: boolean; allowed_domains?: string }
  ) =>
    request<{ project: Project }>(`/api/projects/${projectId}`, {
      method: 'PATCH',
      body: JSON.stringify(payload),
    }),
  rotateProjectKeys: (projectId: string) =>
    request<{ project: Project }>(`/api/projects/${projectId}/rotate-keys`, { method: 'POST' }),
  deleteProject: (projectId: string) =>
    request<{ ok: boolean }>(`/api/projects/${projectId}`, { method: 'DELETE' }),
  sendTestEvent: (projectId: string) =>
    request<{ ok: boolean; events: EventRecord[] }>(`/api/projects/${projectId}/test-event`, {
      method: 'POST',
    }),

  // Analytics
  webAnalytics: (projectId: string, range: string, filters: { field: WebField; value: string }[] = []) => {
    const qs = new URLSearchParams({ range });
    for (const f of filters) qs.append('filter', `${f.field}:${f.value}`);
    return request<WebAnalyticsReport>(`/api/projects/${projectId}/analytics/web?${qs}`);
  },
  listEvents: (
    projectId: string,
    params: { range: string; event_name?: string; distinct_id?: string; search?: string; limit?: number; offset?: number }
  ) => {
    const qs = new URLSearchParams({ range: params.range });
    if (params.event_name) qs.set('event_name', params.event_name);
    if (params.distinct_id) qs.set('distinct_id', params.distinct_id);
    if (params.search) qs.set('search', params.search);
    if (params.limit) qs.set('limit', String(params.limit));
    if (params.offset) qs.set('offset', String(params.offset));
    return request<{ events: EventRecord[]; total: number }>(
      `/api/projects/${projectId}/events?${qs.toString()}`
    );
  },
  listEventNames: (projectId: string, range = '30d') =>
    request<{ event_names: string[] }>(`/api/projects/${projectId}/events/names?range=${range}`),
  queryFunnel: (
    projectId: string,
    payload: {
      steps: string[];
      range: string;
      window_seconds?: number;
      order_mode?: 'strict' | 'any';
      breakdown?: string;
      filters?: PropertyFilter[];
      cohort_id?: string;
      group_type?: string;
      filter_test_accounts?: boolean;
    }
  ) =>
    request<FunnelBreakdownReport>(`/api/projects/${projectId}/analytics/funnel`, {
      method: 'POST',
      body: JSON.stringify(payload),
    }),
  queryRetention: (
    projectId: string,
    range = '90d',
    periods = 8,
    granularity: 'day' | 'week' | 'month' = 'week',
    opts?: {
      start_event?: string;
      return_event?: string;
      cohort_id?: string;
      group_type?: string;
      filter_test_accounts?: boolean;
    }
  ) => {
    const qs = new URLSearchParams({
      range,
      periods: String(periods),
      granularity,
    });
    if (opts?.start_event) qs.set('start_event', opts.start_event);
    if (opts?.return_event) qs.set('return_event', opts.return_event);
    if (opts?.cohort_id) qs.set('cohort_id', opts.cohort_id);
    if (opts?.group_type) qs.set('group_type', opts.group_type);
    if (opts?.filter_test_accounts !== undefined) {
      qs.set('filter_test_accounts', opts.filter_test_accounts ? 'true' : 'false');
    }
    return request<RetentionReport>(
      `/api/projects/${projectId}/analytics/retention?${qs.toString()}`
    );
  },

  // Replays
  listReplays: (projectId: string, range = '30d', limit = 100) =>
    request<{ replays: ReplayItem[] }>(`/api/projects/${projectId}/replays?range=${range}&limit=${limit}`),
  getReplay: (projectId: string, replayId: string) =>
    request<{ replay: ReplayItem; events: unknown[] }>(
      `/api/projects/${projectId}/replays/${replayId}`
    ),

  // Billing
  listPlans: () =>
    request<{ plans: PlanInfo[]; self_hosted: boolean; stripe_configured: boolean }>(
      '/api/billing/plans'
    ),
  createCheckout: (orgId: string, plan: string, interval: 'monthly' | 'yearly') =>
    request<{ url: string }>('/api/billing/checkout', {
      method: 'POST',
      body: JSON.stringify({ org_id: orgId, plan, interval }),
    }),
  createPortal: (orgId: string) =>
    request<{ url: string }>('/api/billing/portal', {
      method: 'POST',
      body: JSON.stringify({ org_id: orgId }),
    }),

  // Managed Reverse Proxies
  listProxies: (orgId: string) =>
    request<{
      proxies: ManagedProxy[];
      proxy_limit: number;
      target_domain: string;
      self_hosted: boolean;
    }>(`/api/orgs/${orgId}/proxies`),
  createProxy: (orgId: string, domain: string) =>
    request<{ proxy: ManagedProxy }>(`/api/orgs/${orgId}/proxies`, {
      method: 'POST',
      body: JSON.stringify({ domain }),
    }),
  verifyProxy: (orgId: string, proxyId: string) =>
    request<{ proxy: ManagedProxy; verification: ProxyVerificationResult }>(
      `/api/orgs/${orgId}/proxies/${proxyId}/verify`,
      { method: 'POST' }
    ),
  deleteProxy: (orgId: string, proxyId: string) =>
    request<{ ok: boolean }>(`/api/orgs/${orgId}/proxies/${proxyId}`, { method: 'DELETE' }),


  // Environments & Flags
  listEnvironments: (pid: string) => request<{ environments: Environment[] }>(`/api/projects/${pid}/environments`),
  createEnvironment: (pid: string, key: string, name: string) =>
    request<{ environment: Environment }>(`/api/projects/${pid}/environments`, { method: 'POST', body: JSON.stringify({ key, name }) }),
  listFlags: (pid: string, envId: string, archived = false) =>
    request<{ flags: FeatureFlag[] }>(`/api/projects/${pid}/flags?env_id=${envId}&archived=${archived}`),
  createFlag: (pid: string, payload: Record<string, unknown>) =>
    request<{ flag: FeatureFlag }>(`/api/projects/${pid}/flags`, { method: 'POST', body: JSON.stringify(payload) }),
  updateFlagMeta: (pid: string, fid: string, payload: Record<string, unknown>) =>
    request<{ flag: FeatureFlag }>(`/api/projects/${pid}/flags/${fid}`, { method: 'PATCH', body: JSON.stringify(payload) }),
  updateFlagConfig: (pid: string, fid: string, envId: string, config: FlagConfig, reason = '') =>
    request<{ config: FlagConfig; flag: FeatureFlag }>(`/api/projects/${pid}/flags/${fid}/environments/${envId}`, {
      method: 'PUT',
      body: JSON.stringify({ config, reason }),
    }),
  copyFlagConfig: (pid: string, fid: string, from_env_id: string, to_env_id: string) =>
    request<{ config: FlagConfig }>(`/api/projects/${pid}/flags/${fid}/copy-config`, {
      method: 'POST',
      body: JSON.stringify({ from_env_id, to_env_id }),
    }),
  archiveFlag: (pid: string, fid: string, archived: boolean) =>
    request<{ ok: boolean }>(`/api/projects/${pid}/flags/${fid}/archive`, { method: 'POST', body: JSON.stringify({ archived }) }),
  deleteFlag: (pid: string, fid: string) => request<{ ok: boolean }>(`/api/projects/${pid}/flags/${fid}`, { method: 'DELETE' }),
  listFlagRevisions: (pid: string, fid: string, envId: string) =>
    request<{ revisions: FlagRevision[] }>(`/api/projects/${pid}/flags/${fid}/environments/${envId}/revisions`),
  rollbackFlag: (pid: string, fid: string, envId: string, version: number) =>
    request<{ config: FlagConfig }>(`/api/projects/${pid}/flags/${fid}/environments/${envId}/rollback`, {
      method: 'POST',
      body: JSON.stringify({ version }),
    }),
  playground: (pid: string, payload: { environment_id: string; flag_key?: string; distinct_id: string; properties?: Record<string, unknown> }) =>
    request<{ result?: EvalTraceResult; results?: Record<string, EvalTraceResult> }>(`/api/projects/${pid}/flags/playground`, {
      method: 'POST',
      body: JSON.stringify(payload),
    }),
  listSegments: (pid: string) => request<{ segments: FlagSegment[] }>(`/api/projects/${pid}/segments`),
  createSegment: (pid: string, payload: Partial<FlagSegment>) =>
    request<{ segment: FlagSegment }>(`/api/projects/${pid}/segments`, { method: 'POST', body: JSON.stringify(payload) }),
  deleteSegment: (pid: string, sid: string) => request<{ ok: boolean }>(`/api/projects/${pid}/segments/${sid}`, { method: 'DELETE' }),

  // Experiments
  listNamespaces: (pid: string) => request<{ namespaces: Namespace[] }>(`/api/projects/${pid}/namespaces`),
  createNamespace: (pid: string, payload: { key: string; name: string; description?: string }) =>
    request<{ namespace: Namespace }>(`/api/projects/${pid}/namespaces`, { method: 'POST', body: JSON.stringify(payload) }),
  deleteNamespace: (pid: string, nid: string) => request<{ ok: boolean }>(`/api/projects/${pid}/namespaces/${nid}`, { method: 'DELETE' }),
  listMetrics: (pid: string) => request<{ metrics: Metric[] }>(`/api/projects/${pid}/metrics`),
  createMetric: (pid: string, payload: Partial<Metric>) =>
    request<{ metric: Metric }>(`/api/projects/${pid}/metrics`, { method: 'POST', body: JSON.stringify(payload) }),
  deleteMetric: (pid: string, mid: string) => request<{ ok: boolean }>(`/api/projects/${pid}/metrics/${mid}`, { method: 'DELETE' }),
  powerCalc: (pid: string, params: Record<string, string>) =>
    request<{ baseline_rate: number; observed_users_30d: number; per_variant: number; total_required: number; estimated_days: number }>(
      `/api/projects/${pid}/experiments/power?${new URLSearchParams(params).toString()}`
    ),
  listExperiments: (pid: string) => request<{ experiments: Experiment[] }>(`/api/projects/${pid}/experiments`),
  createExperiment: (pid: string, payload: Record<string, unknown>) =>
    request<{ experiment: Experiment }>(`/api/projects/${pid}/experiments`, { method: 'POST', body: JSON.stringify(payload) }),
  experimentAction: (pid: string, eid: string, action: 'start' | 'pause' | 'conclude' | 'ship', body?: Record<string, unknown>) =>
    request<{ experiment: Experiment }>(`/api/projects/${pid}/experiments/${eid}/${action}`, {
      method: 'POST',
      body: JSON.stringify(body || {}),
    }),
  experimentResults: (pid: string, eid: string, breakdown = '') =>
    request<ExperimentResultsResponse>(`/api/projects/${pid}/experiments/${eid}/results${breakdown ? `?breakdown=${encodeURIComponent(breakdown)}` : ''}`),
  deleteExperiment: (pid: string, eid: string) => request<{ ok: boolean }>(`/api/projects/${pid}/experiments/${eid}`, { method: 'DELETE' }),

  // Identity
  listPersons: (pid: string, search = '', page: { limit?: number; offset?: number } = {}) =>
    request<{ persons: Person[]; total: number }>(
      `/api/projects/${pid}/persons?search=${encodeURIComponent(search)}&limit=${page.limit ?? 50}&offset=${page.offset ?? 0}`
    ),
  getPerson: (pid: string, personId: string) =>
    request<{ person: Person; events: { id: string; event_name: string; pathname: string; timestamp: string }[]; flags: Record<string, EvalTraceResult> }>(
      `/api/projects/${pid}/persons/${personId}`
    ),
  listGroups: (pid: string, type = '') =>
    request<{ groups: GroupRecord[]; total: number }>(`/api/projects/${pid}/groups?group_type=${encodeURIComponent(type)}`),
  upsertGroup: (pid: string, payload: { group_type: string; group_key: string; properties: Record<string, unknown> }) =>
    request<{ group: GroupRecord }>(`/api/projects/${pid}/groups`, { method: 'POST', body: JSON.stringify(payload) }),
  listCohorts: (pid: string) => request<{ cohorts: Cohort[] }>(`/api/projects/${pid}/cohorts`),
  createCohort: (pid: string, payload: Partial<Cohort>) =>
    request<{ cohort: Cohort }>(`/api/projects/${pid}/cohorts`, { method: 'POST', body: JSON.stringify(payload) }),
  deleteCohort: (pid: string, cid: string) => request<{ ok: boolean }>(`/api/projects/${pid}/cohorts/${cid}`, { method: 'DELETE' }),

  // Product analytics & SQL
  trends: (pid: string, payload: TrendsRequest) =>
    request<TrendsReport>(`/api/projects/${pid}/analytics/trends`, {
      method: 'POST',
      body: JSON.stringify(payload),
    }),
  listGroupTypes: (pid: string) => request<{ group_types: GroupType[] }>(`/api/projects/${pid}/group-types`),
  paths: (pid: string, mode = 'pages', range = '30d', maxSteps = 4) =>
    request<{ mode: string; links: { step: number; source: string; target: string; count: number }[]; nodes: string[] }>(
      `/api/projects/${pid}/analytics/paths?mode=${encodeURIComponent(mode)}&range=${encodeURIComponent(range)}&max_steps=${maxSteps}`
    ),
  stickiness: (pid: string, eventName = '', range = '30d') =>
    request<{ event_name: string; total_users: number; max_days: number; buckets: { days: number; users: number; pct: number }[] }>(
      `/api/projects/${pid}/analytics/stickiness?range=${range}&event_name=${encodeURIComponent(eventName)}`
    ),
  runSQL: (pid: string, query: string) =>
    request<SQLResult>(`/api/projects/${pid}/sql`, { method: 'POST', body: JSON.stringify({ query }) }),
  listDashboards: (pid: string) => request<{ dashboards: Dashboard[] }>(`/api/projects/${pid}/dashboards`),
  getDashboard: (pid: string, did: string) => request<{ dashboard: Dashboard }>(`/api/projects/${pid}/dashboards/${did}`),
  createDashboard: (pid: string, name: string, description = '') =>
    request<{ dashboard: Dashboard }>(`/api/projects/${pid}/dashboards`, { method: 'POST', body: JSON.stringify({ name, description }) }),
  updateDashboard: (pid: string, did: string, payload: Partial<Pick<Dashboard, 'name' | 'description' | 'pinned'>>) =>
    request<{ dashboard: Dashboard }>(`/api/projects/${pid}/dashboards/${did}`, { method: 'PATCH', body: JSON.stringify(payload) }),
  deleteDashboard: (pid: string, did: string) =>
    request<{ ok: boolean }>(`/api/projects/${pid}/dashboards/${did}`, { method: 'DELETE' }),
  listInsights: (pid: string) => request<{ insights: Insight[] }>(`/api/projects/${pid}/insights`),
  createInsight: (pid: string, payload: Pick<Insight, 'name' | 'kind' | 'query_config'> & Partial<Pick<Insight, 'dashboard_id' | 'description' | 'col_span'>>) =>
    request<{ insight: Insight }>(`/api/projects/${pid}/insights`, { method: 'POST', body: JSON.stringify(payload) }),
  updateInsight: (pid: string, iid: string, payload: Partial<Omit<Insight, 'id'>>) =>
    request<{ insight: Insight }>(`/api/projects/${pid}/insights/${iid}`, { method: 'PATCH', body: JSON.stringify(payload) }),
  deleteInsight: (pid: string, iid: string) =>
    request<{ ok: boolean }>(`/api/projects/${pid}/insights/${iid}`, { method: 'DELETE' }),
  insightResult: (pid: string, iid: string, range = '') =>
    request<{ insight: Insight; result: unknown }>(
      `/api/projects/${pid}/insights/${iid}/result${range ? `?range=${encodeURIComponent(range)}` : ''}`
    ),
  getProjectSettings: (pid: string) => request<{ settings: ProjectSettings }>(`/api/projects/${pid}/settings`),
  updateProjectSettings: (pid: string, settings: ProjectSettings) =>
    request<{ settings: ProjectSettings }>(`/api/projects/${pid}/settings`, { method: 'PUT', body: JSON.stringify(settings) }),
  listEventMeta: (pid: string) =>
    request<{ events: { event_name: string; description: string; volume_30d: number; verified: boolean; hidden: boolean }[] }>(`/api/projects/${pid}/events/meta`),
  listActions: (pid: string) => request<{ actions: { id: string; name: string; description: string; steps: unknown[] }[] }>(`/api/projects/${pid}/actions`),
  createAction: (pid: string, name: string, description: string, steps: { event_name: string; url_contains?: string }[]) =>
    request<{ action: { id: string; name: string } }>(`/api/projects/${pid}/actions`, { method: 'POST', body: JSON.stringify({ name, description, steps }) }),

  // Observability
  listErrors: (pid: string, status = 'open', search = '') => {
    const qs = new URLSearchParams({ status });
    if (search.trim()) qs.set('search', search.trim());
    return request<{ issues: ErrorIssue[] }>(`/api/projects/${pid}/errors?${qs.toString()}`);
  },
  getError: (pid: string, issueId: string) => request<{ issue: ErrorIssue; events: ErrorEvent[] }>(`/api/projects/${pid}/errors/${issueId}`),
  updateErrorStatus: (pid: string, issueId: string, status: 'open' | 'resolved' | 'ignored') =>
    request<{ ok: boolean }>(`/api/projects/${pid}/errors/${issueId}`, { method: 'PATCH', body: JSON.stringify({ status }) }),
  listSourceMaps: (pid: string, release = '') =>
    request<{ source_maps: SourceMapRecord[] }>(
      `/api/projects/${pid}/sourcemaps${release.trim() ? `?release=${encodeURIComponent(release.trim())}` : ''}`
    ),
  uploadSourceMap: (pid: string, payload: { release: string; filename: string; content: string }) =>
    request<{ source_map: SourceMapRecord }>(`/api/projects/${pid}/sourcemaps`, {
      method: 'POST',
      body: JSON.stringify(payload),
    }),
  replayTimeline: (pid: string, replayId: string) =>
    request<{ timeline: { id: string; event_name: string; pathname: string; properties_json: string; timestamp: string }[] }>(
      `/api/projects/${pid}/replays/${replayId}/timeline`
    ),
  listSurveys: (pid: string) => request<{ surveys: Survey[] }>(`/api/projects/${pid}/surveys`),
  createSurvey: (pid: string, payload: Partial<Survey>) =>
    request<{ survey: Survey }>(`/api/projects/${pid}/surveys`, { method: 'POST', body: JSON.stringify(payload) }),
  updateSurvey: (pid: string, sid: string, payload: Partial<Survey>) =>
    request<{ survey: Survey }>(`/api/projects/${pid}/surveys/${sid}`, { method: 'PATCH', body: JSON.stringify(payload) }),
  deleteSurvey: (pid: string, sid: string) => request<{ ok: boolean }>(`/api/projects/${pid}/surveys/${sid}`, { method: 'DELETE' }),
  listSurveyResponses: (pid: string, sid: string, limit = 200) =>
    request<{ responses: { id: string; distinct_id: string; answers: Record<string, unknown>; active_flags: Record<string, unknown>; url: string; created_at: string }[] }>(
      `/api/projects/${pid}/surveys/${sid}/responses?limit=${limit}`
    ),
  listWebhooks: (pid: string) => request<{ webhooks: Webhook[] }>(`/api/projects/${pid}/webhooks`),
  createWebhook: (pid: string, payload: Partial<Webhook>) =>
    request<{ webhook: Webhook }>(`/api/projects/${pid}/webhooks`, { method: 'POST', body: JSON.stringify(payload) }),
  deleteWebhook: (pid: string, wid: string) => request<{ ok: boolean }>(`/api/projects/${pid}/webhooks/${wid}`, { method: 'DELETE' }),
  testWebhook: (pid: string, wid: string) => request<{ ok: boolean; status: number }>(`/api/projects/${pid}/webhooks/${wid}/test`, { method: 'POST' }),
  listAgents: (orgId: string) => request<AgentsInfo>(`/api/orgs/${orgId}/agents`),
  createAgentToken: (orgId: string, payload: { name: string; scopes: string[]; project_ids: string[]; expires_in_days: number }) =>
    request<{ token: string; agent: Agent }>(`/api/orgs/${orgId}/agents/tokens`, { method: 'POST', body: JSON.stringify(payload) }),
  revokeAgent: (orgId: string, id: string) => request<{ ok: boolean }>(`/api/orgs/${orgId}/agents/${id}`, { method: 'DELETE' }),
  setAgentPolicy: (orgId: string, policy: AgentPolicy) =>
    request<{ policy: AgentPolicy }>(`/api/orgs/${orgId}/agents/policy`, { method: 'PUT', body: JSON.stringify({ policy }) }),
  listAgentActivity: (orgId: string, opts: { changes: boolean; before?: string; limit: number }) => {
    const qs = new URLSearchParams({ limit: String(opts.limit) });
    if (opts.changes) qs.set('changes', 'true');
    if (opts.before) qs.set('before', opts.before);
    return request<{ activity: AgentActivity[] }>(`/api/orgs/${orgId}/agents/activity?${qs}`);
  },
  getConnect: (sealed: string) => request<ConnectInfo>(`/api/connect?request=${encodeURIComponent(sealed)}`),
  answerConnect: (payload: { request: string; allow: boolean; organization_id?: string; scopes?: string[]; project_ids?: string[] }) =>
    request<{ redirect_to: string }>('/api/connect', { method: 'POST', body: JSON.stringify(payload) }),
  backupNow: (orgId: string) => request<{ ok: boolean; path: string }>(`/api/orgs/${orgId}/maintenance/backup`, { method: 'POST' }),
  pruneNow: (orgId: string) =>
    request<{ ok: boolean; events_deleted: number; replays_deleted: number }>(`/api/orgs/${orgId}/maintenance/prune`, { method: 'POST' }),
};
