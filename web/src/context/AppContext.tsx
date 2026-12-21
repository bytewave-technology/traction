import React, { createContext, useCallback, useContext, useEffect, useState } from 'react';
import { api, type Organization, type Project, type User } from '@/lib/api';

export type DateRange = '24h' | '7d' | '30d' | '90d';

interface AppContextValue {
  user: User | null;
  loading: boolean;
  organizations: Organization[];
  currentOrg: Organization | null;
  projects: Project[];
  currentProject: Project | null;
  range: DateRange;
  selfHosted: boolean;
  stripeConfigured: boolean;
  commandOpen: boolean;
  newFlagTrigger: number;
  setRange: (r: DateRange) => void;
  setCommandOpen: (open: boolean) => void;
  triggerNewFlag: () => void;
  selectOrg: (orgId: string) => Promise<void>;
  selectProject: (projectId: string) => void;
  refreshAuth: () => Promise<void>;
  refreshProjects: (orgId?: string) => Promise<Project[]>;
  logout: () => Promise<void>;
}

const AppContext = createContext<AppContextValue | null>(null);

export function AppProvider({ children }: { children: React.ReactNode }) {
  const [user, setUser] = useState<User | null>(null);
  const [loading, setLoading] = useState(true);
  const [organizations, setOrganizations] = useState<Organization[]>([]);
  const [currentOrg, setCurrentOrg] = useState<Organization | null>(null);
  const [projects, setProjects] = useState<Project[]>([]);
  const [currentProject, setCurrentProject] = useState<Project | null>(null);
  const [range, setRange] = useState<DateRange>('7d');
  const [selfHosted, setSelfHosted] = useState(true);
  const [stripeConfigured, setStripeConfigured] = useState(false);
  const [commandOpen, setCommandOpen] = useState(false);
  const [newFlagTrigger, setNewFlagTrigger] = useState(0);

  const loadProjectsForOrg = useCallback(async (orgId: string) => {
    try {
      const res = await api.listProjects(orgId);
      const list = res.projects || [];
      setProjects(list);
      const savedProjId = localStorage.getItem(`traction_proj_${orgId}`);
      const found = list.find((p) => p.id === savedProjId) || list[0] || null;
      setCurrentProject(found);
      if (found) localStorage.setItem(`traction_proj_${orgId}`, found.id);
      return list;
    } catch {
      setProjects([]);
      setCurrentProject(null);
      return [];
    }
  }, []);

  const refreshAuth = useCallback(async () => {
    try {
      const data = await api.me();
      setUser(data.user);
      setSelfHosted(data.self_hosted);
      setStripeConfigured(data.stripe_configured);
      const orgs = data.organizations || [];
      setOrganizations(orgs);

      const savedOrgId = localStorage.getItem('traction_org');
      const org = orgs.find((o) => o.id === savedOrgId) || orgs[0] || null;
      setCurrentOrg(org);
      if (org) {
        localStorage.setItem('traction_org', org.id);
        await loadProjectsForOrg(org.id);
      } else {
        setProjects([]);
        setCurrentProject(null);
      }
    } catch {
      setUser(null);
      setOrganizations([]);
      setCurrentOrg(null);
      setProjects([]);
      setCurrentProject(null);
    } finally {
      setLoading(false);
    }
  }, [loadProjectsForOrg]);

  useEffect(() => {
    refreshAuth();
  }, [refreshAuth]);

  const selectOrg = useCallback(
    async (orgId: string) => {
      const org = organizations.find((o) => o.id === orgId);
      if (!org) return;
      setCurrentOrg(org);
      localStorage.setItem('traction_org', org.id);
      await loadProjectsForOrg(org.id);
    },
    [organizations, loadProjectsForOrg]
  );

  const selectProject = useCallback(
    (projectId: string) => {
      const proj = projects.find((p) => p.id === projectId);
      if (!proj) return;
      setCurrentProject(proj);
      if (currentOrg) {
        localStorage.setItem(`traction_proj_${currentOrg.id}`, proj.id);
      }
    },
    [projects, currentOrg]
  );

  const refreshProjects = useCallback(
    async (orgId?: string) => {
      const id = orgId || currentOrg?.id;
      if (!id) return [];
      return loadProjectsForOrg(id);
    },
    [currentOrg, loadProjectsForOrg]
  );

  const logout = useCallback(async () => {
    await api.logout().catch(() => {});
    setUser(null);
    setOrganizations([]);
    setCurrentOrg(null);
    setProjects([]);
    setCurrentProject(null);
  }, []);

  const triggerNewFlag = useCallback(() => {
    setNewFlagTrigger((n) => n + 1);
  }, []);

  return (
    <AppContext.Provider
      value={{
        user,
        loading,
        organizations,
        currentOrg,
        projects,
        currentProject,
        range,
        selfHosted,
        stripeConfigured,
        commandOpen,
        newFlagTrigger,
        setRange,
        setCommandOpen,
        triggerNewFlag,
        selectOrg,
        selectProject,
        refreshAuth,
        refreshProjects,
        logout,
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
