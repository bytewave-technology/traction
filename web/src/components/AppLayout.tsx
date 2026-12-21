import { Suspense, useEffect, useRef, useState } from 'react';
import { Link, NavLink, Outlet, useLocation, useNavigate } from 'react-router-dom';
import * as DialogPrimitive from '@radix-ui/react-dialog';
import { Check, ChevronsUpDown, LogOut, Menu, Monitor, Moon, Plus, Search, Sparkles, Sun, X } from 'lucide-react';
import { toast } from 'sonner';
import { ErrorBoundary } from '@/components/ErrorBoundary';
import { api } from '@/lib/api';
import { NAV, SETTINGS, type NavItem } from '@/lib/nav';
import { useTheme, type ThemeChoice } from '@/lib/theme';
import { useProjectPath } from '@/lib/url';
import { cn } from '@/lib/utils';
import { useApp } from '@/context/AppContext';
import { BrandLogo } from '@/components/BrandLogo';
import { CommandMenu } from '@/components/CommandMenu';
import { GettingStarted } from '@/components/GettingStarted';
import { Button } from '@/components/ui/button';
import { Dialog, DialogContent, DialogDescription, DialogHeader, DialogTitle } from '@/components/ui/dialog';
import { Field, Input } from '@/components/ui/input';
import {
  DropdownMenu, DropdownMenuContent, DropdownMenuItem, DropdownMenuLabel, DropdownMenuSeparator, DropdownMenuTrigger,
} from '@/components/ui/menu';
import { errorMessage, SkeletonRows } from '@/components/ui/page';

export const isMac = /Mac|iPhone|iPad/.test(navigator.platform);

export function AppLayout() {
  const { currentProject, setCommandOpen } = useApp();
  const { pathname } = useLocation();
  const [menuOpen, setMenuOpen] = useState(false);
  const main = useRef<HTMLElement>(null);
  useShortcuts();

  useEffect(() => {
    setMenuOpen(false);
    main.current?.scrollTo(0, 0);
  }, [pathname]);

  return (
    <div className="flex h-dvh overflow-hidden">
      <a href="#main" className="sr-only focus:not-sr-only focus:absolute focus:left-3 focus:top-3 focus:z-50 focus:rounded-lg focus:bg-primary focus:px-3 focus:py-2 focus:text-white">
        Skip to content
      </a>
      <aside className="hidden w-60 shrink-0 border-r border-border bg-sidebar lg:flex">
        <Sidebar />
      </aside>

      <div className="flex min-w-0 flex-1 flex-col">
        <div className="flex h-14 shrink-0 items-center gap-1 border-b border-border bg-sidebar px-2 lg:hidden">
          <Button variant="ghost" size="icon" className="h-10 w-10" title="Open menu" onClick={() => setMenuOpen(true)}>
            <Menu className="h-5 w-5" />
          </Button>
          <span className="min-w-0 flex-1 truncate font-medium">{currentProject?.name}</span>
          <Button variant="ghost" size="icon" className="h-10 w-10" title="Search" onClick={() => setCommandOpen(true)}>
            <Search className="h-5 w-5" />
          </Button>
        </div>
        {currentProject?.is_demo && <SampleBar />}
        <main id="main" ref={main} tabIndex={-1} className="min-h-0 flex-1 overflow-y-auto focus:outline-none">
          <div className="mx-auto max-w-[1240px] px-4 pb-16 pt-5 sm:px-6 lg:px-8 lg:pt-7">
            <ErrorBoundary key={pathname}>
              <Suspense fallback={<SkeletonRows />}>
                <Outlet />
              </Suspense>
            </ErrorBoundary>
          </div>
        </main>
      </div>

      <DialogPrimitive.Root open={menuOpen} onOpenChange={setMenuOpen}>
        <DialogPrimitive.Portal>
          <DialogPrimitive.Overlay className="fixed inset-0 z-40 animate-fade-in bg-[#0b0d13]/50 lg:hidden" />
          <DialogPrimitive.Content aria-describedby={undefined} className="fixed inset-y-0 left-0 z-40 flex w-72 max-w-[85vw] animate-sheet-left bg-sidebar shadow-card-lg focus:outline-none lg:hidden">
            <DialogPrimitive.Title className="sr-only">Menu</DialogPrimitive.Title>
            <Sidebar />
            <DialogPrimitive.Close aria-label="Close menu" className="absolute right-2 top-3 inline-flex h-9 w-9 items-center justify-center rounded-lg text-muted">
              <X className="h-4 w-4" />
            </DialogPrimitive.Close>
          </DialogPrimitive.Content>
        </DialogPrimitive.Portal>
      </DialogPrimitive.Root>
      <CommandMenu />
    </div>
  );
}

function Sidebar() {
  const { setCommandOpen } = useApp();
  return (
    <div className="flex min-w-0 flex-1 flex-col">
      <div className="px-3 pb-2 pt-3.5">
        <Link to="/app" className="mb-3 inline-flex rounded px-1.5">
          <BrandLogo size="sm" />
        </Link>
        <ProjectSwitcher />
        <button
          type="button"
          onClick={() => setCommandOpen(true)}
          className="mt-2 flex h-8 w-full items-center gap-2.5 rounded-lg px-2.5 text-sm text-muted transition-colors hover:bg-secondary hover:text-foreground"
        >
          <Search className="h-4 w-4" />
          Search
          <kbd className="kbd-badge ml-auto">{isMac ? '⌘K' : 'Ctrl K'}</kbd>
        </button>
      </div>
      <nav aria-label="Main" className="flex-1 overflow-y-auto px-3 pb-3">
        {NAV.map((group) => (
          <div key={group.label} className="mt-3.5 first:mt-1">
            <div className="px-2.5 pb-1 text-2xs text-subtle">{group.label}</div>
            {group.items.map((item) => (
              <SideLink key={item.page} item={item} />
            ))}
          </div>
        ))}
      </nav>
      <div className="px-3 pb-3">
        <GettingStarted />
        <SideLink item={SETTINGS} />
        <AccountMenu />
      </div>
    </div>
  );
}

function SideLink({ item }: { item: NavItem }) {
  const path = useProjectPath();
  return (
    <NavLink
      to={path(item.page)}
      end={item.page === ''}
      title={`G then ${item.key}`}
      className={({ isActive }) =>
        cn(
          'flex h-8 items-center gap-2.5 rounded-lg px-2.5 text-sm transition-colors',
          isActive ? 'bg-primary/12 font-medium text-accent dark:bg-primary/25' : 'text-foreground/80 hover:bg-secondary hover:text-foreground'
        )
      }
    >
      <item.icon className="h-4 w-4 shrink-0" strokeWidth={1.8} aria-hidden="true" />
      {item.label}
    </NavLink>
  );
}

function ProjectSwitcher() {
  const { organizations, currentOrg, currentProject, allProjects, selectProject, refreshAuth, refreshProjects } = useApp();
  const navigate = useNavigate();
  const [creating, setCreating] = useState<'project' | 'organization' | null>(null);
  const canAdmin = currentOrg?.role === 'owner' || currentOrg?.role === 'admin';
  const hasSample = allProjects.some((p) => p.organization_id === currentOrg?.id && p.is_demo);

  return (
    <>
      <DropdownMenu>
        <DropdownMenuTrigger className="flex w-full items-center gap-2 rounded-lg border border-border-strong bg-surface px-2.5 py-1.5 text-left transition-colors hover:border-subtle/60 data-[state=open]:border-accent">
          <span className="min-w-0 flex-1">
            <span className="block truncate text-sm font-medium">{currentProject?.name ?? 'Choose a project'}</span>
            <span className="block truncate text-2xs text-subtle">{currentOrg?.name}</span>
          </span>
          <ChevronsUpDown className="h-4 w-4 shrink-0 text-subtle" />
        </DropdownMenuTrigger>
        <DropdownMenuContent align="start" className="w-64">
          {organizations.map((org) => (
            <div key={org.id}>
              <DropdownMenuLabel>{org.name}</DropdownMenuLabel>
              {allProjects
                .filter((p) => p.organization_id === org.id)
                .map((p) => (
                  <DropdownMenuItem key={p.id} onSelect={() => selectProject(p.id)}>
                    <span className="min-w-0 flex-1 truncate">{p.name}</span>
                    {p.id === currentProject?.id && <Check aria-label="Current project" />}
                  </DropdownMenuItem>
                ))}
            </div>
          ))}
          <DropdownMenuSeparator />
          {canAdmin && (
            <DropdownMenuItem onSelect={() => setCreating('project')}>
              <Plus /> New project
            </DropdownMenuItem>
          )}
          {canAdmin && !hasSample && currentOrg && (
            <DropdownMenuItem
              onSelect={() =>
                toast.promise(
                  api.createDemoProject(currentOrg.id).then(async ({ project }) => {
                    await refreshProjects();
                    navigate(`/app/${project.id}`);
                  }),
                  { loading: 'Filling a sample project…', success: 'Sample project ready', error: errorMessage }
                )
              }
            >
              <Sparkles /> Add the sample project
            </DropdownMenuItem>
          )}
          <DropdownMenuItem onSelect={() => setCreating('organization')}>
            <Plus /> New organization
          </DropdownMenuItem>
        </DropdownMenuContent>
      </DropdownMenu>

      <CreateDialog
        kind={creating}
        onClose={() => setCreating(null)}
        onCreate={async (name) => {
          if (creating === 'project' && currentOrg) {
            const { project } = await api.createProject(currentOrg.id, { name, replay_enabled: true });
            await refreshProjects();
            navigate(`/app/${project.id}/setup`);
          } else {
            const { project } = await api.createOrg(name);
            await refreshAuth();
            navigate(`/app/${project.id}/setup`);
          }
        }}
      />
    </>
  );
}

function CreateDialog({ kind, onClose, onCreate }: { kind: 'project' | 'organization' | null; onClose: () => void; onCreate: (name: string) => Promise<void> }) {
  const [name, setName] = useState('');
  const [error, setError] = useState('');
  const [saving, setSaving] = useState(false);
  return (
    <Dialog open={kind !== null} onOpenChange={(o) => !o && onClose()}>
      <DialogContent className="max-w-md">
        <DialogHeader>
          <DialogTitle>New {kind}</DialogTitle>
          <DialogDescription>
            {kind === 'project' ? 'One project per app or site. Its events, flags and replays stay apart from the others.' : 'Its own projects, members and plan. It starts with one project.'}
          </DialogDescription>
        </DialogHeader>
        <form
          className="space-y-5"
          onSubmit={async (e) => {
            e.preventDefault();
            setSaving(true);
            setError('');
            try {
              await onCreate(name.trim());
              setName('');
              onClose();
            } catch (err) {
              setError(errorMessage(err));
            } finally {
              setSaving(false);
            }
          }}
        >
          <Field label="Name" error={error}>
            <Input value={name} onChange={(e) => setName(e.target.value)} placeholder={kind === 'project' ? 'Web app' : 'Acme'} required autoFocus />
          </Field>
          <div className="flex justify-end gap-2">
            <Button type="button" variant="secondary" onClick={onClose}>Cancel</Button>
            <Button type="submit" disabled={saving || !name.trim()}>Create {kind}</Button>
          </div>
        </form>
      </DialogContent>
    </Dialog>
  );
}

const THEMES: { value: ThemeChoice; label: string; icon: typeof Sun }[] = [
  { value: 'system', label: 'Match device', icon: Monitor },
  { value: 'light', label: 'Light', icon: Sun },
  { value: 'dark', label: 'Dark', icon: Moon },
];

function AccountMenu() {
  const { user, logout } = useApp();
  const { choice, setTheme } = useTheme();
  const navigate = useNavigate();
  return (
    <DropdownMenu>
      <DropdownMenuTrigger className="mt-1 flex w-full items-center gap-2.5 rounded-lg px-1.5 py-1.5 text-left transition-colors hover:bg-secondary data-[state=open]:bg-secondary">
        <span aria-hidden="true" className="flex h-6 w-6 shrink-0 items-center justify-center rounded-full bg-primary text-2xs font-semibold text-white">
          {(user?.name || user?.email || '?').charAt(0).toUpperCase()}
        </span>
        <span className="min-w-0 flex-1 truncate text-sm">{user?.name || user?.email}</span>
      </DropdownMenuTrigger>
      <DropdownMenuContent align="start" side="top" className="w-56">
        <DropdownMenuLabel><span className="block truncate">{user?.email}</span></DropdownMenuLabel>
        <DropdownMenuSeparator />
        {THEMES.map((t) => (
          <DropdownMenuItem key={t.value} onSelect={() => setTheme(t.value)}>
            <t.icon />
            <span className="flex-1">{t.label}</span>
            {choice === t.value && <Check aria-label="Selected" />}
          </DropdownMenuItem>
        ))}
        <DropdownMenuSeparator />
        <DropdownMenuItem
          onSelect={async () => {
            await logout();
            navigate('/login');
          }}
        >
          <LogOut /> Sign out
        </DropdownMenuItem>
      </DropdownMenuContent>
    </DropdownMenu>
  );
}

function SampleBar() {
  const { allProjects, selectProject } = useApp();
  const real = allProjects.find((p) => !p.is_demo);
  return (
    <div className="flex shrink-0 items-center justify-center gap-3 bg-primary px-4 py-1.5 text-center text-xs text-white">
      <span>Sample data from a made-up notes app.<span className="hidden sm:inline"> Change anything you like.</span></span>
      {real && (
        <button type="button" className="shrink-0 font-semibold underline underline-offset-2" onClick={() => selectProject(real.id)}>
          Go to {real.name}
        </button>
      )}
    </div>
  );
}

/** G then a letter goes to a page, / searches the page or opens the command menu. */
function useShortcuts() {
  const { setCommandOpen } = useApp();
  const navigate = useNavigate();
  const path = useProjectPath();
  const gAt = useRef(0);

  useEffect(() => {
    const onKey = (e: KeyboardEvent) => {
      const el = e.target as HTMLElement | null;
      if (e.metaKey || e.ctrlKey || e.altKey || el?.closest('input, textarea, select, [contenteditable], [role=dialog], [role=menu]')) return;
      const key = e.key.toUpperCase();
      if (key === '/') {
        e.preventDefault();
        const search = document.querySelector<HTMLInputElement>('[data-search]');
        if (search) search.focus();
        else setCommandOpen(true);
      } else if (Date.now() - gAt.current < 900) {
        gAt.current = 0;
        const item = [...NAV.flatMap((g) => g.items), SETTINGS].find((i) => i.key === key);
        if (item) {
          e.preventDefault();
          navigate(path(item.page));
        }
      } else if (key === 'G') gAt.current = Date.now();
    };
    window.addEventListener('keydown', onKey);
    return () => window.removeEventListener('keydown', onKey);
  }, [navigate, path, setCommandOpen]);
}
