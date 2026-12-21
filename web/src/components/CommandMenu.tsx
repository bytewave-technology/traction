import { useEffect } from 'react';
import { useNavigate } from 'react-router-dom';
import { Command } from 'cmdk';
import {
  Activity,
  BarChart3,
  Building2,
  Flag,
  FolderKanban,
  GitBranch,
  Globe,
  Grid3X3,
  Moon,
  PlaySquare,
  Plus,
  Search,
  Settings,
  Sun,
} from 'lucide-react';
import { useApp } from '@/context/AppContext';
import { useTheme } from '@/lib/theme';

export function CommandMenu() {
  const {
    commandOpen,
    setCommandOpen,
    organizations,
    currentOrg,
    projects,
    currentProject,
    selectOrg,
    selectProject,
    triggerNewFlag,
  } = useApp();
  const { theme, toggleTheme } = useTheme();
  const navigate = useNavigate();

  useEffect(() => {
    const onKeyDown = (e: KeyboardEvent) => {
      if ((e.metaKey || e.ctrlKey) && e.key.toLowerCase() === 'k') {
        e.preventDefault();
        setCommandOpen(!commandOpen);
      }
      if (e.key === 'Escape' && commandOpen) {
        setCommandOpen(false);
      }
    };
    window.addEventListener('keydown', onKeyDown);
    return () => window.removeEventListener('keydown', onKeyDown);
  }, [commandOpen, setCommandOpen]);

  if (!commandOpen) return null;

  const runAndClose = (fn: () => void) => {
    setCommandOpen(false);
    fn();
  };

  return (
    <div
      className="fixed inset-0 z-50 flex items-start justify-center bg-black/50 backdrop-blur-sm pt-[14vh] px-4"
      onClick={() => setCommandOpen(false)}
    >
      <div
        className="w-full max-w-xl overflow-hidden rounded-xl border border-border-strong bg-surface text-foreground shadow-2xl ring-1 ring-black/5 dark:ring-white/5"
        onClick={(e) => e.stopPropagation()}
      >
        <Command label="Traction Command Menu" className="divide-y divide-border">
          <div className="flex items-center gap-2 px-3 py-2.5">
            <Search className="h-4 w-4 text-muted shrink-0" />
            <Command.Input
              autoFocus
              placeholder="Jump to page, switch project, or run action..."
              className="w-full bg-transparent text-xs text-foreground placeholder:text-subtle focus:outline-none"
            />
            <span className="kbd-badge">ESC</span>
          </div>

          <Command.List className="max-h-[360px] overflow-y-auto p-1.5">
            <Command.Empty className="py-8 text-center text-xs text-muted">
              No matching commands found.
            </Command.Empty>

            <Command.Group heading="Navigation" className="[&_[cmdk-group-heading]]:px-2 [&_[cmdk-group-heading]]:py-1.5 [&_[cmdk-group-heading]]:text-[10px] [&_[cmdk-group-heading]]:font-medium [&_[cmdk-group-heading]]:uppercase [&_[cmdk-group-heading]]:tracking-wider [&_[cmdk-group-heading]]:text-subtle">
              {[
                { label: 'Web Analytics', to: '/app', icon: BarChart3, keys: ['G', 'W'] },
                { label: 'Events Explorer', to: '/app/events', icon: Activity, keys: ['G', 'E'] },
                { label: 'Funnels', to: '/app/funnels', icon: GitBranch, keys: ['G', 'U'] },
                { label: 'Retention Cohorts', to: '/app/retention', icon: Grid3X3, keys: ['G', 'N'] },
                { label: 'Session Replays', to: '/app/replays', icon: PlaySquare, keys: ['G', 'R'] },
                { label: 'Feature Flags', to: '/app/flags', icon: Flag, keys: ['G', 'F'] },
                { label: 'Reverse Proxy', to: '/app/settings?tab=proxy', icon: Globe, keys: [] },
                { label: 'Settings & Billing', to: '/app/settings', icon: Settings, keys: ['G', 'S'] },
              ].map((item) => (
                <Command.Item
                  key={item.to}
                  value={item.label}
                  onSelect={() => runAndClose(() => navigate(item.to))}
                  className="flex cursor-pointer items-center justify-between rounded-md px-2.5 py-2 text-xs text-muted hover:text-foreground"
                >
                  <span className="flex items-center gap-2.5">
                    <item.icon className="h-3.5 w-3.5 text-subtle" />
                    <span className="text-foreground">{item.label}</span>
                  </span>
                  <span className="flex items-center gap-1">
                    {item.keys.map((k) => (
                      <span key={k} className="kbd-badge">
                        {k}
                      </span>
                    ))}
                  </span>
                </Command.Item>
              ))}
            </Command.Group>

            <Command.Group heading="Quick Actions" className="mt-1 [&_[cmdk-group-heading]]:px-2 [&_[cmdk-group-heading]]:py-1.5 [&_[cmdk-group-heading]]:text-[10px] [&_[cmdk-group-heading]]:font-medium [&_[cmdk-group-heading]]:uppercase [&_[cmdk-group-heading]]:tracking-wider [&_[cmdk-group-heading]]:text-subtle">
              <Command.Item
                value="Create new feature flag"
                onSelect={() =>
                  runAndClose(() => {
                    navigate('/app/flags');
                    setTimeout(() => triggerNewFlag(), 50);
                  })
                }
                className="flex cursor-pointer items-center justify-between rounded-md px-2.5 py-2 text-xs text-foreground"
              >
                <span className="flex items-center gap-2.5">
                  <Plus className="h-3.5 w-3.5 text-primary" />
                  Create Feature Flag
                </span>
                <span className="text-[11px] text-subtle">Action</span>
              </Command.Item>
              <Command.Item
                value="Toggle theme dark light mode"
                onSelect={() => runAndClose(toggleTheme)}
                className="flex cursor-pointer items-center justify-between rounded-md px-2.5 py-2 text-xs text-foreground"
              >
                <span className="flex items-center gap-2.5">
                  {theme === 'dark' ? (
                    <Sun className="h-3.5 w-3.5 text-subtle" />
                  ) : (
                    <Moon className="h-3.5 w-3.5 text-subtle" />
                  )}
                  Switch to {theme === 'dark' ? 'Light' : 'Dark'} Mode
                </span>
              </Command.Item>
            </Command.Group>

            {projects.length > 0 && (
              <Command.Group heading="Switch Project" className="mt-1 [&_[cmdk-group-heading]]:px-2 [&_[cmdk-group-heading]]:py-1.5 [&_[cmdk-group-heading]]:text-[10px] [&_[cmdk-group-heading]]:font-medium [&_[cmdk-group-heading]]:uppercase [&_[cmdk-group-heading]]:tracking-wider [&_[cmdk-group-heading]]:text-subtle">
                {projects.map((p) => (
                  <Command.Item
                    key={p.id}
                    value={`project ${p.name}`}
                    onSelect={() => runAndClose(() => selectProject(p.id))}
                    className="flex cursor-pointer items-center justify-between rounded-md px-2.5 py-2 text-xs text-foreground"
                  >
                    <span className="flex items-center gap-2.5">
                      <FolderKanban className="h-3.5 w-3.5 text-subtle" />
                      {p.name}
                    </span>
                    {currentProject?.id === p.id && (
                      <span className="font-mono text-[10px] text-primary">Active</span>
                    )}
                  </Command.Item>
                ))}
              </Command.Group>
            )}

            {organizations.length > 1 && (
              <Command.Group heading="Switch Organization" className="mt-1 [&_[cmdk-group-heading]]:px-2 [&_[cmdk-group-heading]]:py-1.5 [&_[cmdk-group-heading]]:text-[10px] [&_[cmdk-group-heading]]:font-medium [&_[cmdk-group-heading]]:uppercase [&_[cmdk-group-heading]]:tracking-wider [&_[cmdk-group-heading]]:text-subtle">
                {organizations.map((o) => (
                  <Command.Item
                    key={o.id}
                    value={`organization ${o.name}`}
                    onSelect={() => runAndClose(() => selectOrg(o.id))}
                    className="flex cursor-pointer items-center justify-between rounded-md px-2.5 py-2 text-xs text-foreground"
                  >
                    <span className="flex items-center gap-2.5">
                      <Building2 className="h-3.5 w-3.5 text-subtle" />
                      {o.name}
                    </span>
                    {currentOrg?.id === o.id && (
                      <span className="font-mono text-[10px] text-primary">Active</span>
                    )}
                  </Command.Item>
                ))}
              </Command.Group>
            )}
          </Command.List>
        </Command>
      </div>
    </div>
  );
}
