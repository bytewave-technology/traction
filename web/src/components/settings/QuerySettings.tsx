import { ArrowRight, Plus, X } from 'lucide-react';
import { api, type FilterOperator, type FilterSource, type PathCleaningRule, type ProjectSettings, type PropertyFilter } from '@/lib/api';
import { useInvalidate, useProjectQuery } from '@/lib/query';
import { useApp } from '@/context/AppContext';
import { CalendarFields } from '@/components/TimeZone';
import { Card } from '@/components/ui/badge';
import { Button } from '@/components/ui/button';
import { Field, Input, Select } from '@/components/ui/input';
import { ErrorState, SkeletonRows } from '@/components/ui/page';
import { Slider } from '@/components/ui/slider';
import { SettingsForm, ToggleRow, useDraft } from './form';

const OPERATORS: { id: FilterOperator; label: string }[] = [
  { id: 'not_contains', label: 'does not contain' },
  { id: 'contains', label: 'contains' },
  { id: 'not_equals', label: 'is not' },
  { id: 'equals', label: 'is' },
  { id: 'not_regex', label: 'does not match regex' },
  { id: 'regex', label: 'matches regex' },
];

interface FormProps {
  saved: ProjectSettings;
  save: (changes: Partial<ProjectSettings>) => Promise<void>;
}

/** Loads the settings once for the form that edits a part of them. */
function WithSettings({ form: Form }: { form: React.ComponentType<FormProps> }) {
  const { currentProject } = useApp();
  const invalidate = useInvalidate();
  const q = useProjectQuery(['settings'], (pid) => api.getProjectSettings(pid));
  if (q.isError && !q.data) return <Card><ErrorState error={q.error} onRetry={q.refetch} /></Card>;
  if (!q.data || !currentProject) return <Card><SkeletonRows /></Card>;
  const { settings } = q.data;
  return (
    <Form
      saved={settings}
      save={async (changes) => {
        await api.updateProjectSettings(currentProject.id, { ...settings, ...changes });
        // Test accounts, page rules and the time zone change every report.
        await invalidate();
      }}
    />
  );
}

export const CalendarSettings = () => <WithSettings form={CalendarForm} />;
export const DataSettings = () => <WithSettings form={DataForm} />;
export const ReplaySettings = () => <WithSettings form={ReplayForm} />;
export const FilterSettings = () => (
  <div className="space-y-5">
    <WithSettings form={TestAccountsForm} />
    <WithSettings form={PathsForm} />
  </div>
);

function CalendarForm({ saved, save }: FormProps) {
  const { draft, dirty, set, reset } = useDraft({ timezone: saved.timezone, week_start: saved.week_start });
  return (
    <SettingsForm
      title="Days and weeks"
      description="Changing these recounts every chart, past days included. No data is changed."
      dirty={dirty}
      onDiscard={reset}
      onSave={async () => {
        await save(draft);
        reset();
      }}
    >
      <CalendarFields {...draft} set={set} />
    </SettingsForm>
  );
}

function DataForm({ saved, save }: FormProps) {
  const { currentProject, refreshProjects } = useApp();
  const { draft, dirty, set, reset } = useDraft({
    allowed_domains: currentProject?.allowed_domains ?? '',
    persistence_mode: saved.persistence_mode || 'cookieless',
    ignored_ips: saved.ignored_ips ?? '',
    autocapture: Boolean(saved.autocapture),
    retention_days: saved.retention_days ?? 180,
  });
  return (
    <SettingsForm
      title="Data and privacy"
      description="What is collected, from where, and for how long it is kept."
      dirty={dirty}
      onDiscard={reset}
      onSave={async () => {
        const { allowed_domains, ...settings } = draft;
        await save({ ...settings, ignored_ips: settings.ignored_ips.trim() });
        if (currentProject && allowed_domains.trim() !== (currentProject.allowed_domains ?? '')) {
          await api.updateProject(currentProject.id, { allowed_domains: allowed_domains.trim() });
          await refreshProjects();
        }
        reset();
      }}
    >
      <Field label="Allowed domains" hint="Only pages on these domains, and their subdomains, can send events. Separate them with commas. Empty allows any.">
        <Input value={draft.allowed_domains} onChange={(e) => set({ allowed_domains: e.target.value })} placeholder="acme.com, acme.dev" />
      </Field>
      <Field
        label="How visitors are recognised"
        hint={
          draft.persistence_mode === 'cookieless'
            ? 'Nothing is stored in the browser, so most sites need no consent banner for it. Someone who returns on another day counts as a new visitor until they sign in.'
            : 'An id is kept in the browser, so returning visitors are recognised. You may need consent for this, depending on where your visitors are.'
        }
      >
        <Select value={draft.persistence_mode} onChange={(e) => set({ persistence_mode: e.target.value as ProjectSettings['persistence_mode'] })}>
          <option value="cookieless">Without storing anything</option>
          <option value="localStorage">With an id in the browser</option>
        </Select>
      </Field>
      <ToggleRow
        label="Capture clicks"
        hint="Records every click with the text of what was clicked. Form fields are left out."
        checked={draft.autocapture}
        onChange={(v) => set({ autocapture: v })}
      />
      <Field label="Ignored IP addresses" hint="Events from these are thrown away. Separate them with commas.">
        <Input value={draft.ignored_ips} onChange={(e) => set({ ignored_ips: e.target.value })} placeholder="203.0.113.7, 203.0.113.8" />
      </Field>
      <Field label="Keep data for" hint="Older events, errors and replays are deleted once a day.">
        <span className="flex items-center gap-2 text-sm">
          <Input
            type="number"
            min={1}
            max={3650}
            required
            value={draft.retention_days || ''}
            onChange={(e) => set({ retention_days: Number(e.target.value) })}
            className="w-28"
          />
          days
        </span>
      </Field>
    </SettingsForm>
  );
}

function ReplayForm({ saved, save }: FormProps) {
  const { currentProject, refreshProjects } = useApp();
  const { draft, dirty, set, reset } = useDraft({
    replay_enabled: Boolean(currentProject?.replay_enabled),
    replay_sample_rate: saved.replay_sample_rate ?? 1,
    replay_errors_only: Boolean(saved.replay_errors_only),
    capture_console: Boolean(saved.capture_console),
    capture_network: Boolean(saved.capture_network),
    mask_text_selectors: saved.mask_text_selectors ?? '',
    block_selectors: saved.block_selectors ?? '',
  });
  const percent = Math.round(draft.replay_sample_rate * 100);
  return (
    <SettingsForm
      title="Session replay"
      description="Records what people do on your pages, to play back later. What they type is always hidden."
      dirty={dirty}
      onDiscard={reset}
      onSave={async () => {
        const { replay_enabled, ...settings } = draft;
        await save(settings);
        if (currentProject && replay_enabled !== currentProject.replay_enabled) {
          await api.updateProject(currentProject.id, { replay_enabled });
          await refreshProjects();
        }
        reset();
      }}
    >
      <ToggleRow label="Record sessions" checked={draft.replay_enabled} onChange={(v) => set({ replay_enabled: v })} />
      {draft.replay_enabled && (
        <>
          <div>
            <div className="mb-1.5 flex justify-between text-xs font-medium">
              <span>Share of sessions recorded</span>
              <span className="tabular-nums">{percent}%</span>
            </div>
            <Slider aria-label="Share of sessions recorded" min={0} max={100} step={5} value={[percent]} onValueChange={([v]) => set({ replay_sample_rate: v / 100 })} />
          </div>
          <ToggleRow
            label="Keep only sessions with an error"
            hint="Saves space: a recording is sent once something goes wrong in it."
            checked={draft.replay_errors_only}
            onChange={(v) => set({ replay_errors_only: v })}
          />
          <ToggleRow label="Record the browser console" checked={draft.capture_console} onChange={(v) => set({ capture_console: v })} />
          <ToggleRow label="Record network requests" hint="Address, status and duration of each request." checked={draft.capture_network} onChange={(v) => set({ capture_network: v })} />
          <Field label="Hide the text of" hint="CSS selectors. The text of these elements is replaced before it leaves the browser.">
            <Input value={draft.mask_text_selectors} onChange={(e) => set({ mask_text_selectors: e.target.value })} placeholder=".customer-name, [data-private]" />
          </Field>
          <Field label="Leave out completely" hint="CSS selectors. An empty box is recorded in place of these elements.">
            <Input value={draft.block_selectors} onChange={(e) => set({ block_selectors: e.target.value })} placeholder=".payment-form" />
          </Field>
        </>
      )}
    </SettingsForm>
  );
}

function RemoveButton({ label, onClick }: { label: string; onClick: () => void }) {
  return (
    <Button type="button" variant="ghost" size="icon" title={label} onClick={onClick}>
      <X className="h-4 w-4" />
    </Button>
  );
}

function TestAccountsForm({ saved, save }: FormProps) {
  const { draft, dirty, set, reset } = useDraft({ filters: saved.test_account_filters ?? [] });
  const setFilter = (i: number, p: Partial<PropertyFilter>) => set({ filters: draft.filters.map((f, at) => (at === i ? { ...f, ...p } : f)) });
  return (
    <SettingsForm
      title="Test accounts"
      description="Describe real people, and everyone else counts as a test. Reports with “Hide test accounts” on show only people who match every rule here."
      dirty={dirty}
      onDiscard={reset}
      onSave={async () => {
        await save({ test_account_filters: draft.filters.filter((f) => f.property.trim()) });
        reset();
      }}
    >
      {draft.filters.map((f, i) => (
        <div key={i} className="flex items-start gap-2">
          <div className="grid min-w-0 flex-1 gap-2 sm:grid-cols-[1fr_1fr_1.1fr_1.3fr]">
            <Select aria-label="Property of" value={f.source ?? 'event'} onChange={(e) => setFilter(i, { source: e.target.value as FilterSource })}>
              <option value="person">Person’s</option>
              <option value="event">Event’s</option>
            </Select>
            <Input aria-label="Property" value={f.property} onChange={(e) => setFilter(i, { property: e.target.value })} placeholder="email" />
            <Select aria-label="Comparison" value={f.operator} onChange={(e) => setFilter(i, { operator: e.target.value as FilterOperator })}>
              {OPERATORS.map((o) => <option key={o.id} value={o.id}>{o.label}</option>)}
            </Select>
            <Input aria-label="Value" value={String(f.value ?? '')} onChange={(e) => setFilter(i, { value: e.target.value })} placeholder="@yourcompany.com" />
          </div>
          <RemoveButton label="Remove rule" onClick={() => set({ filters: draft.filters.filter((_, at) => at !== i) })} />
        </div>
      ))}
      <Button
        type="button"
        variant="secondary"
        size="sm"
        onClick={() => set({ filters: [...draft.filters, { source: 'person', property: 'email', operator: 'not_contains', value: '' }] })}
      >
        <Plus className="h-4 w-4" /> Add rule
      </Button>
    </SettingsForm>
  );
}

function PathsForm({ saved, save }: FormProps) {
  const { draft, dirty, set, reset } = useDraft({ rules: saved.path_cleaning_rules ?? [] });
  const setRule = (i: number, p: Partial<PathCleaningRule>) => set({ rules: draft.rules.map((r, at) => (at === i ? { ...r, ...p } : r)) });
  return (
    <SettingsForm
      title="Page addresses"
      description={<>Counts pages that differ only by an id as one. Replacing <code>/w/[^/]+</code> with <code>/w/:id</code> turns <code>/w/83/notes</code> into <code>/w/:id/notes</code>. Rules run from top to bottom.</>}
      dirty={dirty}
      onDiscard={reset}
      onSave={async () => {
        await save({ path_cleaning_rules: draft.rules.filter((r) => r.regex.trim()) });
        reset();
      }}
    >
      {draft.rules.map((r, i) => (
        <div key={i} className="flex items-start gap-2">
          <div className="grid min-w-0 flex-1 items-center gap-2 sm:grid-cols-[1fr_auto_1fr]">
            <Input aria-label="Regex to replace" value={r.regex} onChange={(e) => setRule(i, { regex: e.target.value })} placeholder="/w/[^/]+" className="font-mono text-xs" />
            <ArrowRight className="hidden h-4 w-4 text-subtle sm:block" aria-label="becomes" />
            <Input aria-label="Replace with" value={r.alias} onChange={(e) => setRule(i, { alias: e.target.value })} placeholder="/w/:id" className="font-mono text-xs" />
          </div>
          <RemoveButton label="Remove rule" onClick={() => set({ rules: draft.rules.filter((_, at) => at !== i) })} />
        </div>
      ))}
      <Button type="button" variant="secondary" size="sm" onClick={() => set({ rules: [...draft.rules, { regex: '', alias: '' }] })}>
        <Plus className="h-4 w-4" /> Add rule
      </Button>
    </SettingsForm>
  );
}
