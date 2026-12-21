import { useEffect, useRef, useState } from 'react';
import { NavLink, Outlet, useNavigate } from 'react-router-dom';
import {
  Activity,
  BarChart3,
  Building2,
  ChevronDown,
  Command as CommandIcon,
  Flag,
  FolderKanban,
  GitBranch,
  Grid3X3,
  LogOut,
  Moon,
  PlaySquare,
  Plus,
  Settings,
  Sun,
} from 'lucide-react';
import { useApp, type DateRange } from '@/context/AppContext';
import { useTheme } from '@/lib/theme';
import { BrandLogo } from '@/components/BrandLogo';
import { CommandMenu } from '@/components/CommandMenu';
import { Button } from '@/components/ui/button';
import { Dialog, DialogContent, DialogDescription, DialogHeader, DialogTitle } from '@/components/ui/dialog';
import { Input } from '@/components/ui/input';
import { api } from '@/lib/api';

const NAV_ITEMS = [
  { to: '/app', label: 'Web Analytics', icon: BarChart3, shortcut: ['G', 'W'], end: true },
  { to: '/app/events', label: 'Events', icon: Activity, shortcut: ['G', 'E'] },
  { to: '/app/funnels', label: 'Funnels', icon: GitBranch, shortcut: ['G', 'U'] },
  { to: '/app/retention', label: 'Retention', icon: Grid3X3, shortcut: ['G', 'N'] },
  { to: '/app/replays', label: 'Session Replays', icon: PlaySquare, shortcut: ['G', 'R'] },
  { to: '/app/flags', label: 'Feature Flags', icon: Flag, shortcut: ['G', 'F'] },
  { to: '/app/settings', label: 'Settings & Billing', icon: Settings, shortcut: ['G', 'S'] },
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

  // Linear-style keyboard shortcuts: G+W, G+E, G+F, G+U, G+N, G+R, G+S, and / for search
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
          u: '/app/funnels',
          n: '/app/retention',
          r: '/app/replays',
          f: '/app/flags',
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
      {/* Sidebar */}
      <aside className="flex w-60 shrink-0 flex-col border-r border-border bg-surface">
        {/* Org & Project Switcher */}
        <div className="relative border-b border-border p-3">
          <div className="mb-2.5 flex items-center justify-between px-1">
            <BrandLogo size="sm" />
            <span className="rounded bg-primary/15 px-1.5 py-0.5 font-mono text-[10px] font-medium uppercase text-primary">
              {currentOrg?.plan_tier || 'free'}
            </span>
          </div>

          <button
            type="button"
            onClick={() => setSwitcherOpen((o) => !o)}
            className="flex w-full items-center justify-between rounded-md border border-border bg-surface-elevated px-2.5 py-1.5 text-left transition-colors hover:border-border-strong"
          >
            <div className="min-w-0">
              <div className="truncate text-xs font-medium text-foreground">
                {currentProject?.name || 'Select project'}
              </div>
              <div className="truncate text-[11px] text-muted">
                {currentOrg?.name || 'Workspace'}
              </div>
            </div>
            <ChevronDown className="h-3.5 w-3.5 shrink-0 text-muted" />
          </button>

          {switcherOpen && (
            <>
              <div
                className="fixed inset-0 z-30"
                onClick={() => setSwitcherOpen(false)}
              />
              <div className="absolute left-3 right-3 top-[102px] z-40 rounded-lg border border-border-strong bg-surface p-1.5 shadow-xl ring-1 ring-black/5 dark:ring-white/5">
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
                  className={`flex w-full items-center justify-between rounded px-2 py-1.5 text-left text-xs transition-colors ${
                    org.id === currentOrg?.id
                      ? 'bg-primary/15 text-foreground font-medium'
                      : 'text-muted hover:bg-surface-elevated hover:text-foreground'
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
                  className={`flex w-full items-center justify-between rounded px-2 py-1.5 text-left text-xs transition-colors ${
                    proj.id === currentProject?.id
                      ? 'bg-primary/15 text-foreground font-medium'
                      : 'text-muted hover:bg-surface-elevated hover:text-foreground'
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
                className="flex w-full items-center gap-2 rounded px-2 py-1.5 text-xs text-muted hover:bg-surface-elevated hover:text-foreground"
              >
                <Plus className="h-3.5 w-3.5" />
                New Organization
              </button>
              </div>
            </>
          )}
        </div>

        {/* Cmd+K Search Trigger */}
        <div className="px-3 pt-3">
          <button
            type="button"
            onClick={() => setCommandOpen(true)}
            className="flex w-full items-center justify-between rounded-md border border-border bg-background px-2.5 py-1.5 text-xs text-muted transition-colors hover:border-border-strong hover:text-foreground"
          >
            <span className="flex items-center gap-2">
              <CommandIcon className="h-3 w-3" />
              Command menu...
            </span>
            <span className="kbd-badge">⌘K</span>
          </button>
        </div>

        {/* Navigation */}
        <nav className="flex-1 space-y-0.5 overflow-y-auto px-2 py-3">
          {NAV_ITEMS.map((item) => (
            <NavLink
              key={item.to}
              to={item.to}
              end={item.end}
              className={({ isActive }) =>
                `group flex items-center justify-between rounded-md px-2.5 py-1.5 text-xs font-medium transition-colors duration-150 ${
                  isActive
                    ? 'bg-surface-elevated text-foreground border border-border'
                    : 'text-muted hover:bg-surface-elevated/60 hover:text-foreground border border-transparent'
                }`
              }
            >
              <span className="flex items-center gap-2.5">
                <item.icon className="h-3.5 w-3.5 shrink-0" />
                {item.label}
              </span>
              <span className="hidden items-center gap-0.5 opacity-60 group-hover:opacity-100 sm:flex">
                {item.shortcut.map((k) => (
                  <span key={k} className="kbd-badge">
                    {k}
                  </span>
                ))}
              </span>
            </NavLink>
          ))}
        </nav>

        {/* User Footer */}
        <div className="border-t border-border p-3">
          <div className="flex items-center justify-between gap-2">
            <div className="min-w-0">
              <div className="truncate text-xs font-medium text-foreground">{user?.name}</div>
              <div className="truncate text-[11px] text-muted">{user?.email}</div>
            </div>
            <div className="flex items-center gap-1">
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

      {/* Main Content */}
      <div className="flex flex-1 flex-col min-w-0 overflow-hidden">
        {/* Top Bar */}
        <header className="flex h-12 shrink-0 items-center justify-between border-b border-border bg-surface/80 backdrop-blur-md px-5">
          <div className="flex items-center gap-2 text-xs text-muted">
            <span className="font-medium text-foreground">{currentOrg?.name}</span>
            <span>/</span>
            <span className="font-mono text-foreground">{currentProject?.name}</span>
          </div>

          <div className="flex items-center gap-3">
            {/* Global Period Filter */}
            <div className="flex items-center rounded-md border border-border bg-background p-0.5">
              {RANGES.map((r) => (
                <button
                  key={r}
                  type="button"
                  onClick={() => setRange(r)}
                  className={`rounded px-2.5 py-1 font-mono text-[11px] font-medium transition-colors ${
                    range === r
                      ? 'bg-surface-elevated text-foreground border border-border'
                      : 'text-muted hover:text-foreground border border-transparent'
                  }`}
                >
                  {r}
                </button>
              ))}
            </div>
          </div>
        </header>

        <main className="flex-1 overflow-y-auto p-6">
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
              Isolated multitenant workspace with its own projects, team members, and billing quota.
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
