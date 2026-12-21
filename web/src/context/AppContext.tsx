import React, { createContext, useCallback, useContext, useEffect, useMemo, useState } from 'react';
import { useLocation, useNavigate } from 'react-router-dom';
import { api, type Organization, type Project, type User } from '@/lib/api';
import { queryClient } from '@/lib/query';
import { useUrlState } from '@/lib/url';

export const RANGES = ['24h', '7d', '30d', '90d', '12m'] as const;
export type DateRange = (typeof RANGES)[number];

export const RANGE_LABELS: Record<DateRange, string> = {
  '24h': 'Last 24 hours',
  '7d': 'Last 7 days',
  '30d': 'Last 30 days',
  '90d': 'Last 90 days',
  '12m': 'Last 12 months',
};

interface AppContextValue {
  user: User | null;
  loading: boolean;
  /** The server could not be reached, which is not the same as signed out. */
  offline: boolean;
  organizations: Organization[];
  currentOrg: Organization | null;
  /** The projects of the current organization. */
  projects: Project[];
  allProjects: Project[];
  /** The project in the address: /app/<project>/… */
  currentProject: Project | null;
  range: DateRange;
  selfHosted: boolean;
  stripeConfigured: boolean;
  commandOpen: boolean;
  setRange: (r: DateRange) => void;
  setCommandOpen: (open: boolean) => void;
  selectOrg: (orgId: string) => void;
  selectProject: (projectId: string) => void;
  /** Says whether someone is signed in. */
  refreshAuth: () => Promise<boolean>;
  refreshProjects: () => Promise<Project[]>;
  logout: () => Promise<void>;
}

const AppContext = createContext<AppContextValue | null>(null);

const LAST_PROJECT = 'traction_project';
const LAST_RANGE = 'traction_range';

const isRange = (r: string | null): r is DateRange => RANGES.includes(r as DateRange);

export function AppProvider({ children }: { children: React.ReactNode }) {
  const navigate = useNavigate();
  const { pathname } = useLocation();
  const [user, setUser] = useState<User | null>(null);
  const [loading, setLoading] = useState(true);
  const [offline, setOffline] = useState(false);
  const [organizations, setOrganizations] = useState<Organization[]>([]);
  const [allProjects, setAllProjects] = useState<Project[]>([]);
  const [selfHosted, setSelfHosted] = useState(true);
  const [stripeConfigured, setStripeConfigured] = useState(false);
  const [commandOpen, setCommandOpen] = useState(false);

  const urlProjectId = /^\/app\/([^/]+)/.exec(pathname)?.[1];
  const currentProject = useMemo(() => {
    if (urlProjectId) return allProjects.find((p) => p.id === urlProjectId) ?? null;
    const last = localStorage.getItem(LAST_PROJECT);
    return allProjects.find((p) => p.id === last) ?? allProjects[0] ?? null;
  }, [allProjects, urlProjectId]);
  const currentOrg = organizations.find((o) => o.id === currentProject?.organization_id) ?? organizations[0] ?? null;
  const projects = useMemo(() => allProjects.filter((p) => p.organization_id === currentOrg?.id), [allProjects, currentOrg?.id]);

  useEffect(() => {
    if (currentProject) localStorage.setItem(LAST_PROJECT, currentProject.id);
  }, [currentProject]);

  const [urlRange, setUrlRange] = useUrlState<string>('range', '');
  const [savedRange, setSavedRange] = useState<DateRange>(() => {
    const saved = localStorage.getItem(LAST_RANGE);
    return isRange(saved) ? saved : '7d';
  });
  const range = isRange(urlRange) ? urlRange : savedRange;
  const setRange = useCallback(
    (r: DateRange) => {
      localStorage.setItem(LAST_RANGE, r);
      setSavedRange(r);
      setUrlRange(r);
    },
    [setUrlRange]
  );

  const loadProjects = useCallback(async (orgs: Organization[]) => {
    const lists = await Promise.all(orgs.map((o) => api.listProjects(o.id).then((r) => r.projects ?? [])));
    const all = lists.flat();
    setAllProjects(all);
    return all;
  }, []);

  const refreshAuth = useCallback(async () => {
    try {
      const data = await api.me();
      const orgs = data.organizations ?? [];
      await loadProjects(orgs);
      setOrganizations(orgs);
      setSelfHosted(data.self_hosted);
      setStripeConfigured(data.stripe_configured);
      setUser(data.user);
      setOffline(false);
      return true;
    } catch (e) {
      setOffline(!((e as { status?: number }).status === 401));
      setUser(null);
      setOrganizations([]);
      setAllProjects([]);
      return false;
    } finally {
      setLoading(false);
    }
  }, [loadProjects]);

  useEffect(() => {
    refreshAuth();
  }, [refreshAuth]);

  const refreshProjects = useCallback(() => loadProjects(organizations), [loadProjects, organizations]);

  const selectProject = useCallback(
    (projectId: string) => {
      // The same page of the other project, but not an item of the old one.
      const page = /^\/app\/[^/]+\/([^/]+)/.exec(pathname)?.[1];
      navigate(`/app/${projectId}${page ? `/${page}` : ''}`);
    },
    [navigate, pathname]
  );

  const selectOrg = useCallback(
    (orgId: string) => {
      const first = allProjects.find((p) => p.organization_id === orgId);
      if (first) selectProject(first.id);
    },
    [allProjects, selectProject]
  );

  const logout = useCallback(async () => {
    await api.logout().catch(() => {});
    queryClient.clear();
    setUser(null);
    setOrganizations([]);
    setAllProjects([]);
  }, []);

  return (
    <AppContext.Provider
      value={{
        user, loading, offline, organizations, currentOrg, projects, allProjects, currentProject, range,
        selfHosted, stripeConfigured, commandOpen, setRange, setCommandOpen, selectOrg, selectProject,
        refreshAuth, refreshProjects, logout,
      }}
    >
      {children}
    </AppContext.Provider>
  );
}

export function useApp() {
  const ctx = useContext(AppContext);
  if (!ctx) throw new Error('useApp must be used inside AppProvider');
  return ctx;
}
