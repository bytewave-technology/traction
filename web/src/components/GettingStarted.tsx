import { useState } from 'react';
import { Link } from 'react-router-dom';
import { Check, X } from 'lucide-react';
import { api } from '@/lib/api';
import { useProjectQuery } from '@/lib/query';
import { useProjectPath } from '@/lib/url';
import { useApp } from '@/context/AppContext';

/** The next thing worth setting up in a new project, one at a time. */
export function GettingStarted() {
  const { currentProject } = useApp();
  const path = useProjectPath();
  const key = `traction_setup_done_${currentProject?.id}`;
  const [hidden, setHidden] = useState(() => localStorage.getItem(key) === '1');
  const enabled = !hidden && !currentProject?.is_demo;

  const names = useProjectQuery(['event-names', '12m'], (pid) => api.listEventNames(pid, '12m'), { enabled });
  const flags = useProjectQuery(
    ['flags', 'setup'],
    async (pid) => {
      const env = (await api.listEnvironments(pid)).environments[0];
      return env ? (await api.listFlags(pid, env.id)).flags.length : 0;
    },
    { enabled }
  );
  const dashboards = useProjectQuery(['dashboards'], (pid) => api.listDashboards(pid), { enabled });

  if (!enabled || !names.data || flags.data === undefined || !dashboards.data) return null;
  const events = names.data.event_names;
  const steps = [
    { label: 'Send the first event', done: events.length > 0, page: 'setup' },
    { label: 'Capture an event of your own', done: events.some((n) => !n.startsWith('$')), page: 'setup' },
    { label: 'Create a feature flag', done: flags.data > 0, page: 'flags?new=1' },
    { label: 'Save a dashboard', done: dashboards.data.dashboards.length > 0, page: 'dashboards' },
  ];
  const done = steps.filter((s) => s.done).length;
  if (done === steps.length) return null;

  return (
    <div className="relative mb-2 rounded-xl border border-border bg-surface p-3">
      <div className="mb-2 pr-6 text-xs font-semibold">
        Set up <span className="font-normal tabular-nums text-muted">{done} of {steps.length}</span>
      </div>
      <button
        type="button"
        aria-label="Hide the setup list"
        className="absolute right-1.5 top-1.5 inline-flex h-7 w-7 items-center justify-center rounded-md text-subtle hover:bg-secondary hover:text-foreground"
        onClick={() => {
          localStorage.setItem(key, '1');
          setHidden(true);
        }}
      >
        <X className="h-3.5 w-3.5" />
      </button>
      <ul className="space-y-0.5">
        {steps.map((s) => (
          <li key={s.label} className="flex items-center gap-2 text-xs">
            <span className={`flex h-4 w-4 shrink-0 items-center justify-center rounded-full ${s.done ? 'bg-positive/15 text-positive' : 'border border-border-strong'}`}>
              {s.done && <Check className="h-3 w-3" aria-label="Done" />}
            </span>
            {s.done ? <span className="py-1 text-muted">{s.label}</span> : <Link to={path(s.page)} className="py-1 hover:text-accent">{s.label}</Link>}
          </li>
        ))}
      </ul>
    </div>
  );
}
