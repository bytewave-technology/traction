import { useState } from 'react';
import { ChevronDown } from 'lucide-react';
import { api, type Cohort } from '@/lib/api';
import { useProjectQuery } from '@/lib/query';
import { cn } from '@/lib/utils';
import { Input, Select } from '@/components/ui/input';
import { Switch } from '@/components/ui/switch';
import { eventLabel } from './config';

export function useEventNames() {
  return useProjectQuery(['event-names', '12m'], (pid) => api.listEventNames(pid, '12m'));
}
export function useGroupTypes() {
  return useProjectQuery(['group-types'], (pid) => api.listGroupTypes(pid)).data?.group_types ?? [];
}
export function useCohorts(): Cohort[] {
  return useProjectQuery(['cohorts'], (pid) => api.listCohorts(pid)).data?.cohorts ?? [];
}

/** The properties seen on the latest events and people. */
export function usePropertyNames() {
  const events = useProjectQuery(['property-names', 'event'], async (pid) => {
    const { events } = await api.listEvents(pid, { range: '30d', limit: 200 });
    return names(events.map((e) => parse(e.properties_json)));
  });
  const people = useProjectQuery(['property-names', 'person'], async (pid) => names((await api.listPersons(pid)).persons.map((p) => p.properties)));
  return { event: events.data ?? [], person: people.data ?? [] };
}

function parse(json: string): Record<string, unknown> {
  try {
    return JSON.parse(json || '{}');
  } catch {
    return {};
  }
}

const names = (objects: (Record<string, unknown> | null | undefined)[]) =>
  [...new Set(objects.flatMap((o) => Object.keys(o ?? {})))].filter((k) => !k.startsWith('$')).sort();

export const BUILT_IN_PROPERTIES: { value: string; label: string }[] = [
  { value: '$pathname', label: 'Page' },
  { value: '$host', label: 'Domain' },
  { value: '$referrer', label: 'Referrer' },
  { value: 'utm_source', label: 'UTM source' },
  { value: 'utm_medium', label: 'UTM medium' },
  { value: 'utm_campaign', label: 'UTM campaign' },
  { value: 'country', label: 'Country' },
  { value: '$device_type', label: 'Device' },
  { value: '$browser', label: 'Browser' },
  { value: '$os', label: 'System' },
];

interface Option {
  value: string;
  label: string;
}

const OTHER = '\u0000other';

/** A list to pick from that also takes a name it does not have yet. */
export function PickOrType({
  value,
  onChange,
  groups,
  empty,
  other = 'Type another name…',
  placeholder,
  label,
  className,
}: {
  value: string;
  onChange: (v: string) => void;
  groups: { label?: string; options: Option[] }[];
  /** The label of choosing nothing. Without it, something must be chosen. */
  empty?: string;
  other?: string;
  placeholder?: string;
  label: string;
  className?: string;
}) {
  const [typing, setTyping] = useState(false);
  const known = value === '' || groups.some((g) => g.options.some((o) => o.value === value));
  if (typing) {
    return (
      <Input
        autoFocus
        aria-label={label}
        value={value}
        placeholder={placeholder ?? 'Name, as your code sends it'}
        className={className}
        onChange={(e) => onChange(e.target.value)}
        onBlur={() => setTyping(false)}
        onKeyDown={(e) => (e.key === 'Enter' || e.key === 'Escape') && setTyping(false)}
      />
    );
  }
  return (
    <Select
      aria-label={label}
      value={value}
      className={cn(value === '' && empty === undefined && 'text-subtle', className)}
      onChange={(e) => {
        if (e.target.value === OTHER) {
          onChange('');
          setTyping(true);
        } else onChange(e.target.value);
      }}
    >
      {empty !== undefined ? <option value="">{empty}</option> : value === '' && <option value="">{placeholder ?? 'Choose…'}</option>}
      {!known && <option value={value}>{value}</option>}
      {groups.map((g, i) =>
        g.options.length === 0 ? null : g.label ? (
          <optgroup key={g.label} label={g.label}>
            {g.options.map((o) => <option key={o.value} value={o.value}>{o.label}</option>)}
          </optgroup>
        ) : (
          g.options.map((o) => <option key={`${i}${o.value}`} value={o.value}>{o.label}</option>)
        )
      )}
      <option value={OTHER}>{other}</option>
    </Select>
  );
}

export function EventPicker(props: { value: string; onChange: (v: string) => void; label: string; empty?: string; className?: string }) {
  const all = useEventNames().data?.event_names ?? [];
  const option = (n: string) => ({ value: n, label: eventLabel(n) });
  return (
    <PickOrType
      {...props}
      placeholder="Choose an event…"
      other="Type an event name…"
      groups={[
        { label: 'Your events', options: all.filter((n) => !n.startsWith('$')).map(option) },
        { label: 'Automatic', options: all.filter((n) => n.startsWith('$')).map(option) },
      ]}
    />
  );
}

/** What a chart or funnel is split by, in the server's words: "plan",
 *  "person:email" or "group:company:name". */
export function BreakdownPicker({ value, onChange, className }: { value: string; onChange: (v: string) => void; className?: string }) {
  const properties = usePropertyNames();
  const groupTypes = useGroupTypes();
  return (
    <PickOrType
      label="Split by"
      value={value}
      onChange={onChange}
      className={className}
      empty="Don’t split"
      other="Type a property…"
      placeholder="plan, person:email or flag:my-flag"
      groups={[
        { label: 'Visit', options: BUILT_IN_PROPERTIES },
        { label: 'Event', options: properties.event.map((p) => ({ value: p, label: p })) },
        { label: 'Person', options: properties.person.map((p) => ({ value: `person:${p}`, label: `Person’s ${p}` })) },
        { label: 'Group', options: groupTypes.map((g) => ({ value: `group:${g.group_type}:name`, label: `${g.group_type} name` })) },
      ]}
    />
  );
}

export function breakdownLabel(spec: string): string {
  const known = BUILT_IN_PROPERTIES.find((b) => b.value === spec);
  if (known) return known.label;
  if (spec.startsWith('person:')) return `Person’s ${spec.slice(7)}`;
  if (spec.startsWith('group:')) return spec.slice(6).replace(':', ' ');
  return spec.replace(/^(prop|flag):/, '');
}

export function CountBy({ value, onChange }: { value: string; onChange: (v: string) => void }) {
  const groupTypes = useGroupTypes();
  return (
    <Select value={value} onChange={(e) => onChange(e.target.value)}>
      <option value="">People</option>
      {groupTypes.map((g) => <option key={g.group_type} value={g.group_type}>{capital(g.group_type)}s</option>)}
      {value && !groupTypes.some((g) => g.group_type === value) && <option value={value}>{capital(value)}s</option>}
    </Select>
  );
}

export const capital = (s: string) => s.charAt(0).toUpperCase() + s.slice(1);

export function CohortPicker({ value, onChange, empty = 'Everyone' }: { value: string; onChange: (v: string) => void; empty?: string }) {
  const cohorts = useCohorts();
  return (
    <Select aria-label="Cohort" value={value} onChange={(e) => onChange(e.target.value)}>
      <option value="">{empty}</option>
      {cohorts.map((c) => <option key={c.id} value={c.id}>{c.name}</option>)}
      {value && !cohorts.some((c) => c.id === value) && <option value={value}>Deleted cohort</option>}
    </Select>
  );
}

export function Toggle({ label, checked, onChange }: { label: string; checked: boolean; onChange: (v: boolean) => void }) {
  return (
    <label className="flex w-fit cursor-pointer items-center gap-2.5 text-sm">
      <Switch checked={checked} onCheckedChange={onChange} />
      {label}
    </label>
  );
}

/** The settings most people leave alone, behind one row that says which are on. */
export function Options({ summary, children }: { summary: (string | false | undefined | null)[]; children: React.ReactNode }) {
  const [open, setOpen] = useState(false);
  const on = summary.filter(Boolean);
  return (
    <div>
      <button
        type="button"
        aria-expanded={open}
        onClick={() => setOpen(!open)}
        className="flex max-w-full items-center gap-1.5 rounded-md py-1 text-left text-sm text-muted transition-colors hover:text-foreground"
      >
        <ChevronDown className={cn('h-4 w-4 shrink-0 transition-transform', !open && '-rotate-90')} />
        <span className="shrink-0 font-medium">Options</span>
        {!open && on.length > 0 && <span className="truncate text-xs">{on.join(', ')}</span>}
      </button>
      {open && <div className="mt-3 space-y-4 pb-1">{children}</div>}
    </div>
  );
}
