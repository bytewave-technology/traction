import { useEffect, useState } from 'react';
import { useNavigate } from 'react-router-dom';
import { Command } from 'cmdk';
import * as DialogPrimitive from '@radix-ui/react-dialog';
import { Bug, Flag, FlaskConical, FolderKanban, LayoutDashboard, Moon, Plus, Search, Sun, User, type LucideIcon } from 'lucide-react';
import { api } from '@/lib/api';
import { NAV, SETTINGS } from '@/lib/nav';
import { useProjectQuery } from '@/lib/query';
import { useTheme } from '@/lib/theme';
import { useProjectPath } from '@/lib/url';
import { useApp } from '@/context/AppContext';

/** Ctrl K: goes to any page, dashboard, flag, experiment, person or project. */
export function CommandMenu() {
  const { commandOpen, setCommandOpen } = useApp();
  useEffect(() => {
    const onKey = (e: KeyboardEvent) => {
      if ((e.metaKey || e.ctrlKey) && e.key.toLowerCase() === 'k') {
        e.preventDefault();
        setCommandOpen(!commandOpen);
      }
    };
    window.addEventListener('keydown', onKey);
    return () => window.removeEventListener('keydown', onKey);
  }, [commandOpen, setCommandOpen]);

  return (
    <DialogPrimitive.Root open={commandOpen} onOpenChange={setCommandOpen}>
      <DialogPrimitive.Portal>
        <DialogPrimitive.Overlay className="fixed inset-0 z-50 animate-fade-in bg-[#0b0d13]/50" />
        <DialogPrimitive.Content
          aria-describedby={undefined}
          className="fixed left-1/2 top-[12vh] z-50 w-[calc(100%-2rem)] max-w-xl -translate-x-1/2 animate-fade-in overflow-hidden rounded-xl border border-border-strong bg-surface shadow-card-lg focus:outline-none"
        >
          <DialogPrimitive.Title className="sr-only">Search</DialogPrimitive.Title>
          <Menu close={() => setCommandOpen(false)} />
        </DialogPrimitive.Content>
      </DialogPrimitive.Portal>
    </DialogPrimitive.Root>
  );
}

function Menu({ close }: { close: () => void }) {
  const { allProjects, currentProject, selectProject } = useApp();
  const { theme, toggleTheme } = useTheme();
  const navigate = useNavigate();
  const path = useProjectPath();
  const [text, setText] = useState('');
  const [search, setSearch] = useState('');
  useEffect(() => {
    const t = setTimeout(() => setSearch(text.trim()), 180);
    return () => clearTimeout(t);
  }, [text]);

  const dashboards = useProjectQuery(['dashboards'], (pid) => api.listDashboards(pid));
  const experiments = useProjectQuery(['experiments'], (pid) => api.listExperiments(pid));
  const envs = useProjectQuery(['environments'], (pid) => api.listEnvironments(pid));
  const env = envs.data?.environments[0]?.id ?? '';
  const flags = useProjectQuery(['flags', env], (pid) => api.listFlags(pid, env), { enabled: env !== '' });
  const errors = useProjectQuery(['errors', 'open', ''], (pid) => api.listErrors(pid, 'open'));
  const people = useProjectQuery(['persons', search], (pid) => api.listPersons(pid, search), { enabled: search.length > 1 });

  const go = (page: string) => run(() => navigate(path(page)));
  const run = (fn: () => void) => {
    close();
    fn();
  };

  return (
    <Command label="Search" loop>
      <div className="flex items-center gap-2.5 border-b border-border px-4">
        <Search className="h-4 w-4 shrink-0 text-subtle" />
        <Command.Input value={text} onValueChange={setText} autoFocus placeholder="Go to a page, flag, dashboard or person" className="h-12 w-full bg-transparent text-base outline-none placeholder:text-subtle" />
      </div>
      <Command.List className="max-h-[min(420px,60vh)] overflow-y-auto p-2">
        <Command.Empty className="py-10 text-center text-sm text-muted">Nothing matches “{text}”.</Command.Empty>
        <Command.Group heading="Pages">
          {[...NAV.flatMap((g) => g.items), SETTINGS].map((i) => (
            <Item key={i.page} icon={i.icon} label={i.label} hint={`G ${i.key}`} onSelect={() => go(i.page)} />
          ))}
        </Command.Group>
        <Command.Group heading="Do">
          <Item icon={Plus} label="New feature flag" onSelect={() => go('flags?new=1')} />
          <Item icon={Plus} label="New experiment" onSelect={() => go('experiments?new=1')} />
          <Item icon={theme === 'dark' ? Sun : Moon} label={`Use the ${theme === 'dark' ? 'light' : 'dark'} theme`} onSelect={() => run(toggleTheme)} />
        </Command.Group>
        {search && (
          <>
            <Command.Group heading="Dashboards">
              {dashboards.data?.dashboards.map((d) => <Item key={d.id} icon={LayoutDashboard} label={d.name} value={`dashboard ${d.name} ${d.id}`} onSelect={() => go(`dashboards/${d.id}`)} />)}
            </Command.Group>
            <Command.Group heading="Feature flags">
              {flags.data?.flags.map((f) => <Item key={f.id} icon={Flag} label={f.key} value={`flag ${f.key} ${f.name}`} onSelect={() => go(`flags/${encodeURIComponent(f.key)}`)} />)}
            </Command.Group>
            <Command.Group heading="Experiments">
              {experiments.data?.experiments.map((x) => <Item key={x.id} icon={FlaskConical} label={x.name} value={`experiment ${x.name} ${x.id}`} onSelect={() => go(`experiments/${x.id}`)} />)}
            </Command.Group>
            <Command.Group heading="Errors">
              {errors.data?.issues.map((x) => <Item key={x.id} icon={Bug} label={x.title} value={`error ${x.type} ${x.title} ${x.id}`} onSelect={() => go(`errors/${x.id}`)} />)}
            </Command.Group>
            <Command.Group heading="People">
              {search.length > 1 &&
                people.data?.persons.slice(0, 6).map((p) => {
                  const name = String(p.properties.email ?? p.properties.name ?? p.distinct_ids?.[0] ?? p.id);
                  return <Item key={p.id} icon={User} label={name} value={`person ${name} ${search} ${p.id}`} onSelect={() => go(`persons/${p.id}`)} />;
                })}
            </Command.Group>
          </>
        )}
        {allProjects.length > 1 && (
          <Command.Group heading="Projects">
            {allProjects.filter((p) => p.id !== currentProject?.id).map((p) => (
              <Item key={p.id} icon={FolderKanban} label={p.name} value={`project ${p.name} ${p.id}`} onSelect={() => run(() => selectProject(p.id))} />
            ))}
          </Command.Group>
        )}
      </Command.List>
    </Command>
  );
}

function Item({ icon: Icon, label, value = label, hint, onSelect }: { icon: LucideIcon; label: string; value?: string; hint?: string; onSelect: () => void }) {
  return (
    <Command.Item value={value} onSelect={onSelect} className="flex cursor-pointer items-center gap-3 rounded-lg px-2.5 py-2 text-sm">
      <Icon className="h-4 w-4 shrink-0 text-muted" strokeWidth={1.8} />
      <span className="min-w-0 flex-1 truncate">{label}</span>
      {hint && <span className="text-xs text-subtle">{hint}</span>}
    </Command.Item>
  );
}
