import { useState } from 'react';
import { ChevronDown } from 'lucide-react';
import type { AgentPreset, AgentResource, Role } from '@/lib/api';
import { cn } from '@/lib/utils';
import { Badge } from '@/components/ui/badge';
import { Select } from '@/components/ui/input';
import { type Access, allowedLevels, levelName, sameAccess, toAccess, toScopes } from './permissions';

export interface Choice {
  access: Access;
  /** Empty: every project. */
  projects: string[];
  limited: boolean;
}

/** What an agent may do and where. Used to connect an app and to make a token. */
export function PermissionPicker({
  resources,
  presets,
  role,
  projects,
  value,
  onChange,
}: {
  resources: AgentResource[];
  presets: AgentPreset[];
  role: Role;
  projects: { id: string; name: string }[];
  value: Choice;
  onChange: (next: Choice) => void;
}) {
  const options = presets.map((p) => ({ ...p, access: toAccess(p.scopes, resources, role, value.limited) }));
  // Two presets can come to the same for a low role: show only the first.
  const distinct = options.filter((o, i) => !options.slice(0, i).some((b) => sameAccess(o.access, b.access)));
  const chosen = distinct.find((o) => sameAccess(o.access, value.access));
  const [open, setOpen] = useState(!chosen);
  const groups = [...new Set(resources.map((r) => r.group))];
  const sensitive = resources.filter((r) => r.levels.some((l) => l.action === value.access[r.key] && l.sensitive));

  const limit = (limited: boolean) =>
    onChange({ limited, projects: limited ? value.projects : [], access: toAccess(toScopes(value.access), resources, role, limited) });

  return (
    <div className="space-y-6">
      <fieldset>
        <legend className="mb-2 text-xs font-medium">What it can do</legend>
        <div className="space-y-2">
          {distinct.map((o) => (
            <label
              key={o.key}
              className={cn('flex cursor-pointer items-start gap-3 rounded-lg border px-3.5 py-3 transition-colors', chosen?.key === o.key ? 'border-accent bg-primary/5' : 'border-border hover:border-border-strong')}
            >
              <input type="radio" name="preset" checked={chosen?.key === o.key} onChange={() => onChange({ ...value, access: o.access })} className="mt-1 accent-primary" />
              <span className="min-w-0">
                <span className="block text-sm font-medium">{o.title}</span>
                <span className="mt-0.5 block text-xs text-muted">{o.description}</span>
              </span>
            </label>
          ))}
        </div>
        <button type="button" onClick={() => setOpen(!open)} aria-expanded={open} className="mt-2 inline-flex h-8 items-center gap-1.5 rounded text-sm text-muted hover:text-foreground">
          <ChevronDown className={cn('h-4 w-4 transition-transform', open && 'rotate-180')} />
          {chosen ? 'Choose one by one' : 'Your own choice'}
        </button>
        {open && (
          <div className="mt-2 rounded-lg border border-border">
            {groups.map((g) => (
              <div key={g} className="border-b border-border last:border-0">
                <div className="px-3.5 pt-3 text-2xs text-subtle">{g}</div>
                <ul className="pb-1.5">
                  {resources.filter((r) => r.group === g).map((r) => {
                    const levels = allowedLevels(r, role, value.limited);
                    const level = r.levels.find((l) => l.action === value.access[r.key]);
                    const why = r.org_wide && value.limited ? 'Needs all projects' : 'Your role can’t give this';
                    return (
                      <li key={r.key} className="flex flex-wrap items-center gap-x-4 gap-y-1.5 px-3.5 py-2">
                        <div className="min-w-0 flex-1 basis-48">
                          <div className="flex items-center gap-2 text-sm">{r.title}{level?.sensitive && <Badge variant="warning">Sensitive</Badge>}</div>
                          <p className="text-xs text-muted">{!levels.length ? why : level ? level.description : 'No access'}</p>
                        </div>
                        <Select
                          aria-label={r.title}
                          value={value.access[r.key] ?? ''}
                          disabled={!levels.length}
                          onChange={(e) => onChange({ ...value, access: { ...value.access, [r.key]: e.target.value } })}
                          className="w-full sm:w-48"
                        >
                          <option value="">No access</option>
                          {levels.map((l) => <option key={l.action} value={l.action}>{levelName(r, l.action)}</option>)}
                        </Select>
                      </li>
                    );
                  })}
                </ul>
              </div>
            ))}
          </div>
        )}
        {sensitive.length > 0 && (
          <p className="mt-2 rounded-lg bg-warning/10 px-3 py-2 text-xs text-warning">
            Can affect your customers or your team: {sensitive.map((r) => r.title.toLowerCase()).join(', ')}. Before it deletes something the agent has to stop and confirm, but some apps let it confirm by itself. Set yours to ask you first.
          </p>
        )}
      </fieldset>

      {projects.length > 1 && (
        <fieldset>
          <legend className="mb-2 text-xs font-medium">Where</legend>
          <div className="space-y-2 text-sm">
            <label className="flex cursor-pointer items-center gap-2.5">
              <input type="radio" name="reach" checked={!value.limited} onChange={() => limit(false)} className="accent-primary" /> All projects, new ones too
            </label>
            <label className="flex cursor-pointer items-center gap-2.5">
              <input type="radio" name="reach" checked={value.limited} onChange={() => limit(true)} className="accent-primary" /> Only some projects
            </label>
            {value.limited && (
              <div className="ml-6 max-h-48 space-y-1.5 overflow-y-auto">
                {projects.map((p) => (
                  <label key={p.id} className="flex cursor-pointer items-center gap-2.5">
                    <input
                      type="checkbox"
                      checked={value.projects.includes(p.id)}
                      onChange={(e) => onChange({ ...value, projects: e.target.checked ? [...value.projects, p.id] : value.projects.filter((x) => x !== p.id) })}
                      className="accent-primary"
                    />
                    <span className="truncate">{p.name}</span>
                  </label>
                ))}
              </div>
            )}
          </div>
        </fieldset>
      )}
    </div>
  );
}

/** Why a choice can't be saved yet, or ''. */
export function missingChoice(c: Choice): string {
  if (!toScopes(c.access).length) return 'Choose at least one permission.';
  if (c.limited && !c.projects.length) return 'Choose at least one project.';
  return '';
}
