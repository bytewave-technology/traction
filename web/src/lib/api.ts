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
}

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

export interface FlagRule {
  property: string;
  operator: 'equals' | 'contains' | 'ends_with';
  value: string;
}

export interface FeatureFlag {
  id: string;
  project_id: string;
  key: string;
  description: string;
  enabled: boolean;
  rollout_percentage: number;
  rules: FlagRule[];
  updated_at: string;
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

class ApiError extends Error {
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
  webAnalytics: (projectId: string, range: string) =>
    request<WebAnalyticsReport>(`/api/projects/${projectId}/analytics/web?range=${range}`),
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
  queryFunnel: (projectId: string, steps: string[], range: string) =>
    request<FunnelReport>(`/api/projects/${projectId}/analytics/funnel`, {
      method: 'POST',
      body: JSON.stringify({ steps, range }),
    }),
  queryRetention: (projectId: string, range = '90d', weeks = 8) =>
    request<RetentionReport>(
      `/api/projects/${projectId}/analytics/retention?range=${range}&weeks=${weeks}`
    ),

  // Replays
  listReplays: (projectId: string, range = '30d') =>
    request<{ replays: ReplayItem[] }>(`/api/projects/${projectId}/replays?range=${range}`),
  getReplay: (projectId: string, replayId: string) =>
    request<{ replay: ReplayItem; events: unknown[] }>(
      `/api/projects/${projectId}/replays/${replayId}`
    ),

  // Feature Flags
  listFlags: (projectId: string) =>
    request<{ flags: FeatureFlag[] }>(`/api/projects/${projectId}/flags`),
  createFlag: (
    projectId: string,
    payload: {
      key: string;
      description?: string;
      enabled: boolean;
      rollout_percentage: number;
      rules: FlagRule[];
    }
  ) =>
    request<{ flag: FeatureFlag }>(`/api/projects/${projectId}/flags`, {
      method: 'POST',
      body: JSON.stringify(payload),
    }),
  updateFlag: (
    projectId: string,
    flagId: string,
    payload: Partial<{
      key: string;
      description: string;
      enabled: boolean;
      rollout_percentage: number;
      rules: FlagRule[];
    }>
  ) =>
    request<{ flag: FeatureFlag }>(`/api/projects/${projectId}/flags/${flagId}`, {
      method: 'PATCH',
      body: JSON.stringify(payload),
    }),
  deleteFlag: (projectId: string, flagId: string) =>
    request<{ ok: boolean }>(`/api/projects/${projectId}/flags/${flagId}`, { method: 'DELETE' }),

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
};
