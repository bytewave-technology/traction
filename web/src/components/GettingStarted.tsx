import { useCallback, useEffect, useRef, useState } from 'react';
import { useNavigate } from 'react-router-dom';
import { CheckCircle2, CircleDashed, Sparkles } from 'lucide-react';
import { api } from '@/lib/api';
import { apiV2 } from '@/lib/api_v2';
import { useApp } from '@/context/AppContext';

interface Step {
  id: string;
  label: string;
  done: boolean;
  href: string;
}

export function GettingStarted() {
  const { currentProject, user } = useApp();
  const navigate = useNavigate();
  const [steps, setSteps] = useState<Step[] | null>(null);
  const [open, setOpen] = useState(false);
  const [hidden, setHidden] = useState(false);
  const rootRef = useRef<HTMLDivElement>(null);

  const storageKey = user ? `traction:getting-started:done:${user.id}` : '';

  useEffect(() => {
    if (!storageKey) return;
    if (localStorage.getItem(storageKey) === '1') setHidden(true);
  }, [storageKey]);

  const derive = useCallback(async () => {
    if (!currentProject || hidden) return;
    try {
      const [web, envs, exps] = await Promise.all([
        api.webAnalytics(currentProject.id, '30d').catch(() => null),
        apiV2.listEnvironments(currentProject.id).catch(() => ({ environments: [] })),
        apiV2.listExperiments(currentProject.id).catch(() => ({ experiments: [] })),
      ]);
      const envId = envs.environments?.[0]?.id;
      const flags = envId
        ? await apiV2.listFlagsV2(currentProject.id, envId).catch(() => ({ flags: [] }))
        : { flags: [] };

      const list: Step[] = [
        { id: 'project', label: 'Create your project', done: true, href: '/app/settings' },
        { id: 'events', label: 'Receive your first event', done: (web?.kpis?.total_events || 0) > 0, href: '/app' },
        { id: 'flag', label: 'Create a feature flag', done: (flags.flags || []).length > 0, href: '/app/flags' },
        { id: 'exp', label: 'Launch an A/B experiment', done: (exps.experiments || []).length > 0, href: '/app/experiments' },
      ];
      if (list.every((s) => s.done) && storageKey) {
        localStorage.setItem(storageKey, '1');
        setHidden(true);
        return;
      }
      setSteps(list);
    } catch {
      // Decoration never renders an error state.
    }
  }, [currentProject, hidden, storageKey]);

  useEffect(() => {
    derive();
  }, [derive]);

  useEffect(() => {
    if (!open) return;
    const onDown = (e: MouseEvent) => {
      if (!rootRef.current?.contains(e.target as Node)) setOpen(false);
    };
    const onKey = (e: KeyboardEvent) => {
      if (e.key === 'Escape') setOpen(false);
    };
    window.addEventListener('mousedown', onDown);
    window.addEventListener('keydown', onKey);
    return () => {
      window.removeEventListener('mousedown', onDown);
      window.removeEventListener('keydown', onKey);
    };
  }, [open]);

  if (hidden || !steps) return null;
  const doneCount = steps.filter((s) => s.done).length;
  if (doneCount === steps.length) return null;

  return (
    <div ref={rootRef} className="relative">
      <button
        type="button"
        onClick={() => setOpen((o) => !o)}
        className="inline-flex items-center gap-1.5 rounded-full border border-border bg-surface px-2.5 py-1 text-[11px] font-medium text-foreground shadow-card transition-colors hover:bg-surface-elevated"
      >
        <Sparkles className="h-3 w-3 text-primary" />
        <span className="tabular-nums">
          {doneCount}/{steps.length} setup
        </span>
      </button>

      {open && (
        <div className="pane-in absolute right-0 top-9 z-50 w-64 rounded-xl border border-border-strong bg-surface p-2 shadow-card-lg">
          <div className="flex items-center justify-between px-2 py-1.5">
            <span className="text-[11px] font-medium text-foreground">Getting started</span>
            <span className="font-mono text-[10px] text-subtle tabular-nums">
              {doneCount} of {steps.length}
            </span>
          </div>
          <div className="mx-2 mb-2 h-1 overflow-hidden rounded-full bg-secondary">
            <div
              className="h-full rounded-full bg-primary transition-all duration-300"
              style={{ width: `${(doneCount / steps.length) * 100}%` }}
            />
          </div>
          <ul className="space-y-0.5">
            {steps.map((s) => (
              <li key={s.id}>
                <button
                  type="button"
                  onClick={() => {
                    setOpen(false);
                    navigate(s.href);
                  }}
                  className="flex w-full items-center gap-2 rounded-lg px-2 py-1.5 text-left text-xs transition-colors hover:bg-secondary/70"
                >
                  {s.done ? (
                    <CheckCircle2 className="h-3.5 w-3.5 shrink-0 text-positive" />
                  ) : (
                    <CircleDashed className="h-3.5 w-3.5 shrink-0 text-subtle" />
                  )}
                  <span className={s.done ? 'text-muted line-through' : 'text-foreground'}>
                    {s.label}
                  </span>
                </button>
              </li>
            ))}
          </ul>
          <div className="mt-1 border-t border-border pt-1">
            <button
              type="button"
              onClick={() => {
                if (storageKey) localStorage.setItem(storageKey, '1');
                setHidden(true);
                setOpen(false);
              }}
              className="w-full rounded-lg px-2 py-1 text-left text-[11px] text-subtle transition-colors hover:bg-secondary/60 hover:text-muted"
            >
              Dismiss checklist
            </button>
          </div>
        </div>
      )}
    </div>
  );
}
