import { useEffect, useRef, useState } from 'react';
import { NavLink, Outlet, useNavigate } from 'react-router-dom';
import {
  Activity,
  BarChart3,
  Bug,
  Building2,
  ChevronDown,
  Command as CommandIcon,
  Database,
  Flag,
  FlaskConical,
  FolderKanban,
  GitBranch,
  Grid3X3,
  LogOut,
  MessageSquare,
  Moon,
  PlaySquare,
  Plus,
  Settings,
  Sun,
  Users,
} from 'lucide-react';
import { useApp, type DateRange } from '@/context/AppContext';
import { useTheme } from '@/lib/theme';
import { BrandLogo } from '@/components/BrandLogo';
import { CommandMenu } from '@/components/CommandMenu';
import { GettingStarted } from '@/components/GettingStarted';
import { Button } from '@/components/ui/button';
import { Dialog, DialogContent, DialogDescription, DialogHeader, DialogTitle } from '@/components/ui/dialog';
import { Input } from '@/components/ui/input';
import { api } from '@/lib/api';

const NAV_GROUPS = [
  {
    label: 'Analytics',
    items: [
      { to: '/app', label: 'Overview', icon: BarChart3, shortcut: ['G', 'W'], end: true },
      { to: '/app/events', label: 'Events', icon: Activity, shortcut: ['G', 'E'] },
      { to: '/app/insights', label: 'Insights & SQL', icon: Database, shortcut: ['G', 'I'] },
      { to: '/app/funnels', label: 'Funnels', icon: GitBranch, shortcut: ['G', 'U'] },
      { to: '/app/retention', label: 'Retention', icon: Grid3X3, shortcut: ['G', 'N'] },
      { to: '/app/persons', label: 'Persons & Groups', icon: Users, shortcut: ['G', 'P'] },
    ],
  },
  {
    label: 'Release',
    items: [
      { to: '/app/flags', label: 'Feature Flags', icon: Flag, shortcut: ['G', 'F'] },
      { to: '/app/experiments', label: 'Experiments', icon: FlaskConical, shortcut: ['G', 'X'] },
    ],
  },
  {
    label: 'Observe',
    items: [
      { to: '/app/replays', label: 'Session Replays', icon: PlaySquare, shortcut: ['G', 'R'] },
      { to: '/app/errors', label: 'Errors', icon: Bug, shortcut: ['G', 'D'] },
      { to: '/app/surveys', label: 'Surveys & Alerts', icon: MessageSquare, shortcut: ['G', 'V'] },
    ],
  },
  {
    label: 'System',
    items: [{ to: '/app/settings', label: 'Settings', icon: Settings, shortcut: ['G', 'S'] }],
  },
];

const RANGES: DateRange[] = ['24h', '7d', '30d', '90d'];

export function AppLayout() {
  const {
    user,
    organizations,
    currentOrg,
    projects,
    currentProject,
    range,
    setRange,
    setCommandOpen,
    selectOrg,
    selectProject,
    refreshAuth,
    logout,
  } = useApp();
  const { theme, toggleTheme } = useTheme();
  const navigate = useNavigate();

  const [switcherOpen, setSwitcherOpen] = useState(false);
  const [newOrgOpen, setNewOrgOpen] = useState(false);
  const [newOrgName, setNewOrgName] = useState('');
  const [creatingOrg, setCreatingOrg] = useState(false);
  const gPressedAt = useRef<number>(0);

  useEffect(() => {
    const onKeyDown = (e: KeyboardEvent) => {
      const target = e.target as HTMLElement | null;
      const isInput =
        target &&
        (target.tagName === 'INPUT' ||
          target.tagName === 'TEXTAREA' ||
          target.tagName === 'SELECT' ||
          target.isContentEditable);

      if (isInput || e.metaKey || e.ctrlKey || e.altKey) return;

      const key = e.key.toLowerCase();
      if (key === '/') {
        const searchEl = document.querySelector<HTMLInputElement>('[data-global-search="true"]');
        if (searchEl) {
          e.preventDefault();
          searchEl.focus();
        } else {
          e.preventDefault();
          setCommandOpen(true);
        }
        return;
      }

      if (key === 'g') {
        gPressedAt.current = Date.now();
        return;
      }

      if (Date.now() - gPressedAt.current < 900) {
        gPressedAt.current = 0;
        const map: Record<string, string> = {
          w: '/app',
          e: '/app/events',
          i: '/app/insights',
          u: '/app/funnels',
          n: '/app/retention',
          p: '/app/persons',
          r: '/app/replays',
          f: '/app/flags',
          x: '/app/experiments',
          d: '/app/errors',
          v: '/app/surveys',
          s: '/app/settings',
        };
        if (map[key]) {
          e.preventDefault();
          navigate(map[key]);
        }
      }
    };

    window.addEventListener('keydown', onKeyDown);
    return () => window.removeEventListener('keydown', onKeyDown);
  }, [navigate, setCommandOpen]);

  const handleCreateOrg = async (e: React.FormEvent) => {
    e.preventDefault();
    if (!newOrgName.trim()) return;
    setCreatingOrg(true);
    try {
      const res = await api.createOrg(newOrgName.trim());
      localStorage.setItem('traction_org', res.organization.id);
      await refreshAuth();
      setNewOrgName('');
      setNewOrgOpen(false);
    } finally {
      setCreatingOrg(false);
    }
  };

  return (
    <div className="flex h-screen w-full overflow-hidden bg-background text-foreground">
      {/* Calm Matte Sidebar */}
      <aside className="flex w-60 shrink-0 flex-col border-r border-border bg-sidebar">
        <div className="relative p-3">
          <div className="mb-3 flex items-center justify-between px-1">
            <BrandLogo size="sm" />
            <span className="rounded-full bg-secondary px-2 py-0.5 font-mono text-[9.5px] font-medium uppercase tracking-wider text-muted">
              {currentOrg?.plan_tier || 'free'}
            </span>
          </div>

          <button
            type="button"
            onClick={() => setSwitcherOpen((o) => !o)}
            className="flex w-full items-center justify-between rounded-xl border border-border bg-surface px-2.5 py-2 text-left shadow-card transition-colors hover:border-border-strong"
          >
            <div className="min-w-0">
              <div className="truncate text-xs font-medium text-foreground">
                {currentProject?.name || 'Select project'}
              </div>
              <div className="truncate text-[11px] text-subtle">{currentOrg?.name || 'Workspace'}</div>
            </div>
            <ChevronDown className="h-3.5 w-3.5 shrink-0 text-subtle" />
          </button>

          {switcherOpen && (
            <>
              <div className="fixed inset-0 z-30" onClick={() => setSwitcherOpen(false)} />
              <div className="pane-in absolute left-3 right-3 top-[104px] z-40 rounded-xl border border-border-strong bg-surface p-1.5 shadow-card-lg">
                <div className="px-2 py-1 text-[10px] font-medium uppercase tracking-wider text-subtle">
                  Organizations
                </div>
                {organizations.map((org) => (
                  <button
                    key={org.id}
                    type="button"
                    onClick={() => {
                      selectOrg(org.id);
                      setSwitcherOpen(false);
                    }}
                    className={`flex w-full items-center justify-between rounded-lg px-2 py-1.5 text-left text-xs transition-colors ${
                      org.id === currentOrg?.id
                        ? 'bg-secondary text-foreground font-medium'
                        : 'text-muted hover:bg-secondary/50 hover:text-foreground'
                    }`}
                  >
                    <span className="flex items-center gap-2 truncate">
                      <Building2 className="h-3.5 w-3.5 shrink-0" />
                      <span className="truncate">{org.name}</span>
                    </span>
                    <span className="font-mono text-[10px] uppercase text-subtle">{org.role}</span>
                  </button>
                ))}

                <div className="my-1 border-t border-border" />
                <div className="px-2 py-1 text-[10px] font-medium uppercase tracking-wider text-subtle">
                  Projects
                </div>
                {projects.map((proj) => (
                  <button
                    key={proj.id}
                    type="button"
                    onClick={() => {
                      selectProject(proj.id);
                      setSwitcherOpen(false);
                    }}
                    className={`flex w-full items-center justify-between rounded-lg px-2 py-1.5 text-left text-xs transition-colors ${
                      proj.id === currentProject?.id
                        ? 'bg-secondary text-foreground font-medium'
                        : 'text-muted hover:bg-secondary/50 hover:text-foreground'
                    }`}
                  >
                    <span className="flex items-center gap-2 truncate">
                      <FolderKanban className="h-3.5 w-3.5 shrink-0" />
                      <span className="truncate">{proj.name}</span>
                    </span>
                  </button>
                ))}

                <div className="my-1 border-t border-border" />
                <button
                  type="button"
                  onClick={() => {
                    setSwitcherOpen(false);
                    setNewOrgOpen(true);
                  }}
                  className="flex w-full items-center gap-2 rounded-lg px-2 py-1.5 text-xs text-muted hover:bg-secondary/60 hover:text-foreground"
                >
                  <Plus className="h-3.5 w-3.5" />
                  New Organization
                </button>
              </div>
            </>
          )}
        </div>

        {/* Cmd+K Search Trigger */}
        <div className="px-3 pb-2">
          <button
            type="button"
            onClick={() => setCommandOpen(true)}
            className="flex w-full items-center justify-between rounded-lg border border-border/80 bg-surface/60 px-2.5 py-1.5 text-xs text-subtle transition-colors hover:border-border-strong hover:text-foreground"
          >
            <span className="flex items-center gap-2">
              <CommandIcon className="h-3 w-3" />
              Search or jump...
            </span>
            <span className="kbd-badge">⌘K</span>
          </button>
        </div>

        {/* Calm Grouped Navigation */}
        <nav className="flex-1 space-y-4 overflow-y-auto px-2.5 py-2">
          {NAV_GROUPS.map((group) => (
            <div key={group.label}>
              <div className="mb-1 px-2.5 text-[10px] font-medium uppercase tracking-wider text-subtle/80">
                {group.label}
              </div>
              <div className="space-y-0.5">
                {group.items.map((item) => (
                  <NavLink
                    key={item.to}
                    to={item.to}
                    end={item.end}
                    className={({ isActive }) =>
                      `group flex items-center justify-between rounded-lg px-2.5 py-1.5 text-[12.5px] transition-all duration-150 ${
                        isActive
                          ? 'bg-surface text-foreground font-medium shadow-pill'
                          : 'text-muted hover:bg-surface/50 hover:text-foreground'
                      }`
                    }
                  >
                    <span className="flex items-center gap-2.5">
                      <item.icon className="h-3.5 w-3.5 shrink-0 opacity-80" />
                      {item.label}
                    </span>
                    <span className="hidden items-center gap-0.5 opacity-0 transition-opacity group-hover:opacity-75 sm:flex">
                      {item.shortcut.map((k) => (
                        <span key={k} className="kbd-badge">
                          {k}
                        </span>
                      ))}
                    </span>
                  </NavLink>
                ))}
              </div>
            </div>
          ))}
        </nav>

        {/* User Footer */}
        <div className="border-t border-border p-3">
          <div className="flex items-center justify-between gap-2">
            <div className="min-w-0">
              <div className="truncate text-xs font-medium text-foreground">{user?.name}</div>
              <div className="truncate text-[11px] text-subtle">{user?.email}</div>
            </div>
            <div className="flex items-center gap-0.5">
              <Button
                variant="ghost"
                size="icon"
                onClick={toggleTheme}
                title={`Switch to ${theme === 'dark' ? 'light' : 'dark'} mode`}
              >
                {theme === 'dark' ? <Sun className="h-3.5 w-3.5" /> : <Moon className="h-3.5 w-3.5" />}
              </Button>
              <Button
                variant="ghost"
                size="icon"
                onClick={async () => {
                  await logout();
                  navigate('/login');
                }}
                title="Sign out"
              >
                <LogOut className="h-3.5 w-3.5" />
              </Button>
            </div>
          </div>
        </div>
      </aside>

      {/* Main Content Area with Progressive Blur Header */}
      <div className="relative flex min-w-0 flex-1 flex-col overflow-hidden">
        <header className="relative z-20 flex h-14 shrink-0 items-center justify-between px-6">
          {/* Open Analytics–inspired 3-layer progressive blur fade */}
          <div className="header-blur-stack" aria-hidden="true">
            <div className="header-blur-layer-1" />
            <div className="header-blur-layer-2" />
            <div className="header-blur-layer-3" />
          </div>

          <div className="relative flex items-center gap-2 text-xs text-subtle">
            <span className="font-medium text-foreground/90">{currentOrg?.name}</span>
            <span aria-hidden="true" className="h-3.5 w-px rotate-12 bg-border-strong" />
            <span className="font-mono text-[11.5px] text-muted">{currentProject?.name}</span>
          </div>

          <div className="relative flex items-center gap-2.5">
            <GettingStarted />
            <div className="seg-group">
              {RANGES.map((r) => (
                <button
                  key={r}
                  type="button"
                  onClick={() => setRange(r)}
                  className={`seg-pill font-mono ${range === r ? 'seg-pill-active' : 'seg-pill-idle'}`}
                >
                  {r}
                </button>
              ))}
            </div>
          </div>
        </header>

        <main className="flex-1 overflow-y-auto px-6 pb-10 pt-2">
          <div className="mx-auto max-w-6xl">
            <Outlet />
          </div>
        </main>
      </div>

      <CommandMenu />

      <Dialog open={newOrgOpen} onOpenChange={setNewOrgOpen}>
        <DialogContent>
          <DialogHeader>
            <DialogTitle>Create Organization</DialogTitle>
            <DialogDescription>
              Isolated workspace with its own projects, environments, and team members.
            </DialogDescription>
          </DialogHeader>
          <form onSubmit={handleCreateOrg} className="space-y-4">
            <div className="space-y-1.5">
              <label className="text-xs font-medium text-muted">Organization Name</label>
              <Input
                value={newOrgName}
                onChange={(e) => setNewOrgName(e.target.value)}
                placeholder="Acme Engineering"
                required
                autoFocus
              />
            </div>
            <div className="flex justify-end gap-2">
              <Button type="button" variant="outline" onClick={() => setNewOrgOpen(false)}>
                Cancel
              </Button>
              <Button type="submit" disabled={creatingOrg}>
                {creatingOrg ? 'Creating...' : 'Create Organization'}
              </Button>
            </div>
          </form>
        </DialogContent>
      </Dialog>
    </div>
  );
}
