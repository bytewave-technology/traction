import { useState } from 'react';
import { Link, useParams } from 'react-router-dom';
import { ChevronLeft, ChevronRight, CirclePlay, Plus, Trash2, X } from 'lucide-react';
import { toast } from 'sonner';
import { api, type Cohort, type GroupRecord, type Person } from '@/lib/api';
import { eventLabel, personName, useItemRoute } from '@/lib/activity';
import { useInvalidate, useProjectQuery } from '@/lib/query';
import { useProjectPath, useUrlState } from '@/lib/url';
import { cn, countryName, formatDate, formatDateTime, formatDurationMs, formatRelativeTime, plural } from '@/lib/utils';
import { useApp } from '@/context/AppContext';
import { propertyRows, PropertyTable, SectionTitle } from '@/components/PropertyTable';
import { SearchInput } from '@/components/SearchInput';
import { Badge, Card } from '@/components/ui/badge';
import { Button } from '@/components/ui/button';
import { useConfirm } from '@/components/ui/confirm';
import { Dialog, SheetBody, SheetContent, SheetFooter, SheetHeader } from '@/components/ui/dialog';
import { Field, Input, Select } from '@/components/ui/input';
import { EmptyState, errorMessage, ErrorState, PageHeader, SkeletonRows, Tabs } from '@/components/ui/page';

type Tab = 'people' | 'groups' | 'cohorts';

export function PersonsPage() {
  const { personId } = useParams();
  const [tab, setTab] = useUrlState<Tab>('tab', 'people');
  const { close } = useItemRoute('persons');
  return (
    <>
      <PageHeader title="People" description="Who uses your product, the companies they belong to, and the cohorts you put them in." />
      <Tabs
        label="People, groups and cohorts"
        value={tab}
        onChange={setTab}
        className="mb-5"
        tabs={[
          { value: 'people', label: 'People' },
          { value: 'groups', label: 'Groups' },
          { value: 'cohorts', label: 'Cohorts' },
        ]}
      />
      {tab === 'groups' ? <Groups /> : tab === 'cohorts' ? <Cohorts /> : <People />}
      <Dialog open={Boolean(personId)} onOpenChange={(o) => !o && close()}>
        {personId && <PersonSheet key={personId} id={personId} />}
      </Dialog>
    </>
  );
}

function useCanEdit() {
  const { currentOrg } = useApp();
  return currentOrg?.role !== 'viewer';
}

// ---------------------------------------------------------------- People

const PAGE = 50;
/** Already said by the first column, or not worth a glance. */
const NOT_KEY = new Set(['name', 'email', 'group_key']);

function People() {
  const [search, setSearch] = useUrlState<string>('q', '');
  const [page, setPage] = useState(0);
  const { open, href } = useItemRoute('persons');
  const q = useProjectQuery(['persons', search, page], (pid) => api.listPersons(pid, search, { limit: PAGE, offset: page * PAGE }));
  const people = q.data?.persons ?? [];
  const total = q.data?.total ?? 0;

  return (
    <>
      <div className="mb-4 flex flex-wrap items-center gap-3">
        <SearchInput label="Search by name, email or property" value={search} onChange={(v) => { setPage(0); setSearch(v); }} className="sm:w-80" />
        {q.data && <span className="ml-auto text-xs tabular-nums text-muted">{total === 1 ? '1 person' : `${total.toLocaleString('en-US')} people`}</span>}
      </div>
      <Card className="overflow-hidden">
        {q.isError && !q.data ? (
          <ErrorState error={q.error} onRetry={q.refetch} />
        ) : !q.data ? (
          <SkeletonRows rows={10} />
        ) : people.length === 0 ? (
          search ? (
            <EmptyState title="Nobody matches" description="Search looks at names, emails, IDs and every property." />
          ) : (
            <EmptyState
              title="Nobody is identified yet"
              description={<>Call <code>traction.identify(user.id, {'{'} email, name {'}'})</code> after someone signs in, and they appear here with everything they did before.</>}
            />
          )
        ) : (
          <table className={cn('w-full table-fixed text-sm transition-opacity', q.isPlaceholderData && 'opacity-60')}>
            <thead className="table-head">
              <tr>
                <th className="px-4 py-2.5 font-medium">Person</th>
                <th className="hidden px-4 py-2.5 font-medium md:table-cell">Properties</th>
                <th className="hidden w-32 px-4 py-2.5 font-medium lg:table-cell">First seen</th>
                <th className="w-28 px-4 py-2.5 text-right font-medium">Last seen</th>
              </tr>
            </thead>
            <tbody className="divide-y divide-border">
              {people.map((p) => (
                <tr key={p.id} onClick={() => open(p.id)} className="cursor-pointer transition-colors hover:bg-surface-elevated">
                  <td className="px-4 py-2.5">
                    <div className="flex items-center gap-3">
                      <Avatar name={personName(p)} />
                      <div className="min-w-0">
                        <Link to={href(p.id)} state={{ fromList: true }} onClick={(e) => e.stopPropagation()} className="block truncate font-medium hover:text-accent">
                          {personName(p)}
                        </Link>
                        {Boolean(p.properties?.email) && p.properties.email !== personName(p) && (
                          <span className="block truncate text-xs text-muted">{String(p.properties.email)}</span>
                        )}
                      </div>
                    </div>
                  </td>
                  <td className="hidden px-4 py-2.5 md:table-cell"><KeyProperties properties={p.properties} /></td>
                  <td className="hidden px-4 py-2.5 text-xs text-muted lg:table-cell" title={formatDateTime(p.first_seen_at)}>{formatDate(p.first_seen_at)}</td>
                  <td className="whitespace-nowrap px-4 py-2.5 text-right text-xs tabular-nums text-muted" title={formatDateTime(p.last_seen_at)}>{formatRelativeTime(p.last_seen_at)}</td>
                </tr>
              ))}
            </tbody>
          </table>
        )}
      </Card>
      {total > PAGE && (
        <div className="mt-3 flex items-center justify-end gap-2 text-xs tabular-nums text-muted">
          <span className="mr-1">{page * PAGE + 1} to {Math.min(total, (page + 1) * PAGE)} of {total.toLocaleString('en-US')}</span>
          <Button variant="secondary" size="sm" disabled={page === 0} onClick={() => setPage((n) => n - 1)}><ChevronLeft className="h-3.5 w-3.5" /> Back</Button>
          <Button variant="secondary" size="sm" disabled={(page + 1) * PAGE >= total} onClick={() => setPage((n) => n + 1)}>Next <ChevronRight className="h-3.5 w-3.5" /></Button>
        </div>
      )}
    </>
  );
}

function Avatar({ name }: { name: string }) {
  const letters = name.split(/[\s.@_-]+/).filter(Boolean).slice(0, 2).map((w) => w[0]).join('').toUpperCase();
  return (
    <span aria-hidden="true" className="flex h-8 w-8 shrink-0 items-center justify-center rounded-full bg-primary/12 text-2xs font-semibold text-accent dark:bg-primary/25">
      {letters}
    </span>
  );
}

/** The first few properties, each with its name so the value means something. */
function KeyProperties({ properties, max = 3 }: { properties: Record<string, unknown>; max?: number }) {
  const rows = propertyRows(properties).filter((r) => !NOT_KEY.has(String(r.name)) && r.value !== '' && r.value !== null);
  // What people sort customers by comes first.
  const rank = (n: string) => { const i = ['plan', 'role', 'country', 'seats'].indexOf(n); return i < 0 ? 9 : i; };
  rows.sort((a, b) => rank(String(a.name)) - rank(String(b.name)));
  return (
    <span className="flex min-w-0 gap-x-4 overflow-hidden text-xs">
      {rows.slice(0, max).map((r) => (
        <span key={String(r.name)} className="truncate">
          <span className="text-subtle">{r.name}</span>{' '}
          {r.name === 'country' ? countryName(String(r.value)) : String(r.value)}
        </span>
      ))}
    </span>
  );
}

function PersonSheet({ id }: { id: string }) {
  const path = useProjectPath();
  const q = useProjectQuery(['person', id], (pid) => api.getPerson(pid, id), { keepPrevious: false });
  const replays = useProjectQuery(['replays', '90d'], (pid) => api.listReplays(pid, '90d'));

  if (q.isError) {
    return <SheetContent><SheetHeader title="Person" /><ErrorState error={q.error} onRetry={q.refetch} /></SheetContent>;
  }
  if (!q.data) {
    return <SheetContent><SheetHeader title="Loading…" /><SkeletonRows /></SheetContent>;
  }
  const { person } = q.data;
  const name = personName(person);
  const email = String(person.properties?.email ?? '');
  const ids = person.distinct_ids ?? [];
  const events = [...q.data.events].sort((a, b) => b.timestamp.localeCompare(a.timestamp)).slice(0, 50);
  const flags = Object.values(q.data.flags ?? {}).sort((a, b) => a.flag_key.localeCompare(b.flag_key));
  const sessions = (replays.data?.replays ?? []).filter((r) => ids.includes(r.distinct_id)).slice(0, 5);

  return (
    <SheetContent>
      <SheetHeader
        title={name}
        description={
          <>
            {email && email !== name && <span className="block [overflow-wrap:anywhere]">{email}</span>}
            <span title={formatDateTime(person.last_seen_at)}>Last seen {formatRelativeTime(person.last_seen_at)}</span>, first on {formatDate(person.first_seen_at)}
          </>
        }
      />
      <SheetBody>
        <SectionTitle>Properties</SectionTitle>
        {Object.keys(person.properties ?? {}).length > 0 ? (
          <PropertyTable rows={propertyRows(person.properties)} />
        ) : (
          <p className="text-sm text-muted">Nothing was sent about this person besides their ID.</p>
        )}

        {sessions.length > 0 && (
          <>
            <SectionTitle>Session replays</SectionTitle>
            <ul className="divide-y divide-border rounded-lg border border-border">
              {sessions.map((r) => (
                <li key={r.id}>
                  <Link to={path(`replays/${r.id}`)} className="flex min-h-10 items-center gap-2.5 px-3 py-2 text-sm hover:bg-surface-elevated">
                    <CirclePlay className="h-4 w-4 shrink-0 text-accent" />
                    <span className="flex-1" title={formatDateTime(r.started_at)}>{formatRelativeTime(r.started_at)}</span>
                    {r.has_errors && <Badge variant="negative">Error</Badge>}
                    <span className="text-xs tabular-nums text-muted">{formatDurationMs(r.duration_ms)}</span>
                  </Link>
                </li>
              ))}
            </ul>
          </>
        )}

        <SectionTitle action={events.length > 0 && ids[0] && <Link to={path(`events?person=${encodeURIComponent(ids[ids.length - 1])}`)} className="link text-xs">Open in Events</Link>}>
          Recent activity
        </SectionTitle>
        {events.length === 0 ? (
          <p className="text-sm text-muted">No events in the last 90 days.</p>
        ) : (
          <ol className="max-h-80 divide-y divide-border overflow-y-auto rounded-lg border border-border" tabIndex={0} aria-label="Recent activity">
            {events.map((ev) => (
              <li key={ev.id} className="flex items-baseline gap-3 px-3 py-2 text-sm">
                <span className="min-w-0 flex-1 truncate" title={ev.event_name}>
                  {eventLabel(ev.event_name)} <span className="text-muted">{ev.pathname}</span>
                </span>
                <span className="shrink-0 text-xs tabular-nums text-muted" title={formatDateTime(ev.timestamp)}>{formatRelativeTime(ev.timestamp)}</span>
              </li>
            ))}
          </ol>
        )}

        {flags.length > 0 && (
          <>
            <SectionTitle>Feature flags they get</SectionTitle>
            <ul className="divide-y divide-border rounded-lg border border-border">
              {flags.map((f) => (
                <li key={f.flag_key}>
                  <Link to={path(`flags/${encodeURIComponent(f.flag_key)}`)} className="flex min-h-10 items-center gap-3 px-3 py-2 text-sm hover:bg-surface-elevated">
                    <span className="min-w-0 flex-1 truncate">{f.flag_key}</span>
                    <Badge variant={f.enabled ? 'positive' : 'default'}>{flagValue(f)}</Badge>
                  </Link>
                </li>
              ))}
            </ul>
          </>
        )}

        <SectionTitle>{ids.length === 1 ? 'ID' : 'IDs'}</SectionTitle>
        {ids.length > 1 && <p className="mb-2 text-sm text-muted">Events sent under any of these count as the same person.</p>}
        <PropertyTable rows={ids.map((d, i) => ({ name: ids.length === 1 ? 'Distinct ID' : `ID ${i + 1}`, value: d }))} />
      </SheetBody>
    </SheetContent>
  );
}

function flagValue(f: { enabled: boolean; variant: string }): string {
  if (!f.enabled) return 'Off';
  return !f.variant || f.variant === 'true' || f.variant === 'on' ? 'On' : f.variant;
}

// ---------------------------------------------------------------- Groups

function Groups() {
  const canEdit = useCanEdit();
  const [search, setSearch] = useUrlState<string>('group', '');
  const [editing, setEditing] = useState<GroupRecord | 'new' | null>(null);
  const q = useProjectQuery(['groups'], (pid) => api.listGroups(pid));
  const groups = q.data?.groups ?? [];
  const text = search.toLowerCase();
  const shown = groups.filter((g) => !text || `${g.group_type} ${g.group_key} ${JSON.stringify(g.properties)}`.toLowerCase().includes(text));
  const add = canEdit && <Button onClick={() => setEditing('new')}><Plus className="h-4 w-4" /> New group</Button>;

  return (
    <>
      <div className="mb-4 flex flex-wrap items-center justify-between gap-3">
        <SearchInput label="Search groups" value={search} onChange={setSearch} />
        {groups.length > 0 && add}
      </div>
      <Card className="overflow-hidden">
        {q.isError && !q.data ? (
          <ErrorState error={q.error} onRetry={q.refetch} />
        ) : !q.data ? (
          <SkeletonRows />
        ) : groups.length === 0 ? (
          <EmptyState
            title="No groups yet"
            description={<>Groups are the companies, teams or workspaces your users belong to. Send one with <code>traction.group('company', 'acme')</code>, or add it by hand.</>}
            action={add}
          />
        ) : shown.length === 0 ? (
          <EmptyState title="No group matches" />
        ) : (
          <table className="w-full table-fixed text-sm">
            <thead className="table-head">
              <tr>
                <th className="px-4 py-2.5 font-medium">Group</th>
                <th className="hidden px-4 py-2.5 font-medium sm:table-cell">Properties</th>
                <th className="w-28 px-4 py-2.5 text-right font-medium">Updated</th>
              </tr>
            </thead>
            <tbody className="divide-y divide-border">
              {shown.map((g) => (
                <tr key={`${g.group_type}:${g.group_key}`} onClick={() => setEditing(g)} className="cursor-pointer transition-colors hover:bg-surface-elevated">
                  <td className="px-4 py-2.5">
                    <button type="button" className="block max-w-full truncate text-left font-medium hover:text-accent">{String(g.properties?.name || g.group_key)}</button>
                    <span className="block truncate text-xs text-muted">{g.group_type}{g.properties?.name ? `, ${g.group_key}` : ''}</span>
                  </td>
                  <td className="hidden px-4 py-2.5 sm:table-cell"><KeyProperties properties={g.properties} /></td>
                  <td className="whitespace-nowrap px-4 py-2.5 text-right text-xs tabular-nums text-muted" title={formatDateTime(g.updated_at)}>{formatRelativeTime(g.updated_at)}</td>
                </tr>
              ))}
            </tbody>
          </table>
        )}
      </Card>
      <Dialog open={editing !== null} onOpenChange={(o) => !o && setEditing(null)}>
        {editing && <GroupSheet group={editing === 'new' ? null : editing} canEdit={canEdit} onDone={() => setEditing(null)} />}
      </Dialog>
    </>
  );
}

interface PropDraft { name: string; value: string; original?: unknown }

/** "12" is a number and "true" a yes, as they would be in code. */
function typed(d: PropDraft): unknown {
  if (d.original !== undefined && draftText(d.original) === d.value) return d.original;
  const v = d.value.trim();
  if (v === 'true' || v === 'false') return v === 'true';
  return v !== '' && !/^0\d/.test(v) && Number.isFinite(Number(v)) ? Number(v) : v;
}
const draftText = (v: unknown) => (typeof v === 'object' && v !== null ? JSON.stringify(v) : String(v ?? ''));

function GroupSheet({ group, canEdit, onDone }: { group: GroupRecord | null; canEdit: boolean; onDone: () => void }) {
  const { currentProject } = useApp();
  const invalidate = useInvalidate();
  const types = useProjectQuery(['group-types'], (pid) => api.listGroupTypes(pid));
  const [type, setType] = useState(group?.group_type ?? '');
  const [key, setKey] = useState(group?.group_key ?? '');
  const [props, setProps] = useState<PropDraft[]>(() =>
    group
      ? Object.entries(group.properties ?? {}).filter(([k]) => k !== 'group_key').map(([name, v]) => ({ name, value: draftText(v), original: v }))
      : [{ name: 'name', value: '' }]
  );
  const [error, setError] = useState('');
  const [saving, setSaving] = useState(false);
  const known = types.data?.group_types ?? [];
  const typeValue = type || (group ? '' : known[0]?.group_type ?? '');

  if (!canEdit && group) {
    return (
      <SheetContent>
        <SheetHeader title={String(group.properties?.name || group.group_key)} description={group.group_type} />
        <SheetBody><PropertyTable rows={propertyRows(group.properties)} /></SheetBody>
      </SheetContent>
    );
  }

  const update = (i: number, patch: Partial<PropDraft>) => setProps((prev) => prev.map((p, j) => (j === i ? { ...p, ...patch } : p)));

  return (
    <SheetContent>
      <SheetHeader title={group ? String(group.properties?.name || group.group_key) : 'New group'} description={group ? group.group_type : 'A company, team or workspace that your users belong to.'} />
      <form
        className="flex min-h-0 flex-1 flex-col"
        onSubmit={async (e) => {
          e.preventDefault();
          if (!currentProject) return;
          setSaving(true);
          setError('');
          try {
            const properties = Object.fromEntries(props.filter((p) => p.name.trim()).map((p) => [p.name.trim(), typed(p)]));
            await api.upsertGroup(currentProject.id, { group_type: typeValue.trim(), group_key: key.trim(), properties });
            invalidate('groups');
            invalidate('group-types');
            toast.success(group ? 'Group saved' : 'Group added');
            onDone();
          } catch (err) {
            setError(errorMessage(err));
          } finally {
            setSaving(false);
          }
        }}
      >
        <SheetBody className="space-y-5">
          {!group && (
            <div className="grid gap-4 sm:grid-cols-2">
              <Field label="Kind" hint="Such as company or workspace">
                <Input list="known-group-types" value={type} onChange={(e) => setType(e.target.value)} placeholder={known[0]?.group_type ?? 'company'} required={!known.length} />
                <datalist id="known-group-types">{known.map((t) => <option key={t.group_type} value={t.group_type} />)}</datalist>
              </Field>
              <Field label="ID" hint="The one your own database uses">
                <Input value={key} onChange={(e) => setKey(e.target.value)} placeholder="acme" required autoFocus />
              </Field>
            </div>
          )}
          <fieldset>
            <legend className="mb-2 text-sm font-semibold">Properties</legend>
            <div className="space-y-2">
              {props.map((p, i) => (
                <div key={i} className="flex items-center gap-2">
                  {p.original !== undefined ? (
                    <span className="w-2/5 shrink-0 truncate pl-1 text-sm text-muted" title={p.name}>{p.name}</span>
                  ) : (
                    <Input aria-label="Property name" value={p.name} onChange={(e) => update(i, { name: e.target.value })} placeholder="plan" className="w-2/5 shrink-0" />
                  )}
                  <Input aria-label={`Value of ${p.name || 'the property'}`} value={p.value} onChange={(e) => update(i, { value: e.target.value })} placeholder="pro" />
                  {p.original === undefined && (
                    <Button type="button" variant="ghost" size="icon" title="Remove this property" onClick={() => setProps((prev) => prev.filter((_, j) => j !== i))}><X className="h-4 w-4" /></Button>
                  )}
                </div>
              ))}
            </div>
            <Button type="button" variant="ghost" size="sm" className="mt-2" onClick={() => setProps((prev) => [...prev, { name: '', value: '' }])}><Plus className="h-3.5 w-3.5" /> Add a property</Button>
          </fieldset>
          {error && <p role="alert" className="text-sm text-negative">{error}</p>}
        </SheetBody>
        <SheetFooter>
          <Button type="button" variant="secondary" onClick={onDone}>Cancel</Button>
          <Button type="submit" disabled={saving}>{group ? 'Save group' : 'Add group'}</Button>
        </SheetFooter>
      </form>
    </SheetContent>
  );
}

// ---------------------------------------------------------------- Cohorts

type Condition = Cohort['definition']['conditions'][number];

const OPERATORS: { value: string; label: string; noValue?: boolean }[] = [
  { value: 'equals', label: 'is' },
  { value: 'not_equals', label: 'is not' },
  { value: 'contains', label: 'contains' },
  { value: 'not_contains', label: 'does not contain' },
  { value: 'gt', label: 'is more than' },
  { value: 'lt', label: 'is less than' },
  { value: 'exists', label: 'is set', noValue: true },
  { value: 'not_exists', label: 'is not set', noValue: true },
];

function describe(c: Condition): string {
  if (c.kind === 'event') {
    const times = (c.min_count ?? 1) > 1 ? `at least ${c.min_count} times` : 'at least once';
    return `did ${eventLabel(c.event ?? '')} ${times} in the last ${plural(c.days || 30, 'day')}`;
  }
  const op = OPERATORS.find((o) => o.value === c.operator);
  return `${c.property} ${op?.label ?? c.operator ?? 'is'}${op?.noValue ? '' : ` ${String(c.value ?? '')}`}`;
}

function Cohorts() {
  const canEdit = useCanEdit();
  const { currentProject } = useApp();
  const confirm = useConfirm();
  const invalidate = useInvalidate();
  const [creating, setCreating] = useState(false);
  const q = useProjectQuery(['cohorts'], (pid) => api.listCohorts(pid));
  const cohorts = q.data?.cohorts ?? [];
  const add = canEdit && <Button onClick={() => setCreating(true)}><Plus className="h-4 w-4" /> New cohort</Button>;

  const remove = async (c: Cohort) => {
    if (!currentProject) return;
    if (!(await confirm({ title: `Delete ${c.name}?`, description: 'Flags, experiments and charts that use this cohort stop matching anyone. This can’t be undone.', action: 'Delete cohort' }))) return;
    try {
      await api.deleteCohort(currentProject.id, c.id);
      invalidate('cohorts');
      toast.success('Cohort deleted');
    } catch (e) {
      toast.error(errorMessage(e));
    }
  };

  return (
    <>
      {cohorts.length > 0 && (
        <div className="mb-4 flex flex-wrap items-center justify-between gap-3">
          <p className="max-w-xl text-sm text-muted">People join and leave a cohort on their own as they match its rules. Use one in flags, experiments and insights.</p>
          {add}
        </div>
      )}
      <Card className="overflow-hidden">
        {q.isError && !q.data ? (
          <ErrorState error={q.error} onRetry={q.refetch} />
        ) : !q.data ? (
          <SkeletonRows rows={4} />
        ) : cohorts.length === 0 ? (
          <EmptyState title="No cohorts yet" description="A cohort is everyone who matches some rules, such as people who paid in the last 30 days. Use one to target a flag or compare charts." action={add} />
        ) : (
          <ul className="divide-y divide-border">
            {cohorts.map((c) => (
              <li key={c.id} className="flex items-start gap-4 px-4 py-3">
                <div className="min-w-0 flex-1">
                  <div className="font-medium">{c.name}</div>
                  <p className="mt-0.5 text-sm text-muted [overflow-wrap:anywhere]">
                    {(c.definition?.conditions ?? []).map(describe).join(c.definition?.match === 'any' ? ', or ' : ', and ') || c.description || 'No rules'}
                  </p>
                </div>
                <span className="shrink-0 text-right text-sm font-medium tabular-nums">
                  {c.member_count === 1 ? '1 person' : `${c.member_count.toLocaleString('en-US')} people`}
                </span>
                {canEdit && <Button variant="ghost" size="icon" title={`Delete ${c.name}`} className="-my-1" onClick={() => remove(c)}><Trash2 className="h-4 w-4" /></Button>}
              </li>
            ))}
          </ul>
        )}
      </Card>
      <Dialog open={creating} onOpenChange={setCreating}>{creating && <CohortSheet onDone={() => setCreating(false)} />}</Dialog>
    </>
  );
}

const newEventRule = (): Condition => ({ kind: 'event', event: '', min_count: 1, days: 30 });

function CohortSheet({ onDone }: { onDone: () => void }) {
  const { currentProject } = useApp();
  const invalidate = useInvalidate();
  const names = useProjectQuery(['event-names', '90d'], (pid) => api.listEventNames(pid, '90d'));
  const sample = useProjectQuery(['persons', '', 0], (pid) => api.listPersons(pid, '', { limit: PAGE }));
  const properties = [...new Set((sample.data?.persons ?? []).flatMap((p: Person) => Object.keys(p.properties ?? {})))].sort();
  const [name, setName] = useState('');
  const [description, setDescription] = useState('');
  const [match, setMatch] = useState<'all' | 'any'>('all');
  const [rules, setRules] = useState<Condition[]>([newEventRule()]);
  const [error, setError] = useState('');
  const [saving, setSaving] = useState(false);
  const update = (i: number, patch: Partial<Condition>) => setRules((prev) => prev.map((r, j) => (j === i ? { ...r, ...patch } : r)));

  return (
    <SheetContent>
      <SheetHeader title="New cohort" description="Everyone who matches the rules is in it, today and later." />
      <form
        className="flex min-h-0 flex-1 flex-col"
        onSubmit={async (e) => {
          e.preventDefault();
          if (!currentProject) return;
          setSaving(true);
          setError('');
          try {
            const { cohort } = await api.createCohort(currentProject.id, { name: name.trim(), description: description.trim(), definition: { match, conditions: rules } });
            invalidate('cohorts');
            toast.success(`${cohort.name} created`);
            onDone();
          } catch (err) {
            setError(errorMessage(err));
          } finally {
            setSaving(false);
          }
        }}
      >
        <SheetBody className="space-y-5">
          <Field label="Name"><Input value={name} onChange={(e) => setName(e.target.value)} placeholder="Power users" required autoFocus /></Field>
          <Field label="Description" hint="Optional"><Input value={description} onChange={(e) => setDescription(e.target.value)} /></Field>
          <div>
            <div className="mb-2 flex flex-wrap items-center gap-2 text-sm">
              People who match
              <Select aria-label="How many rules must match" value={match} onChange={(e) => setMatch(e.target.value as 'all' | 'any')} className="w-auto">
                <option value="all">all of these</option>
                <option value="any">any of these</option>
              </Select>
            </div>
            <div className="space-y-3">
              {rules.map((r, i) => (
                <div key={i} className="flex items-start gap-2 rounded-lg border border-border p-3">
                  <div className="flex min-w-0 flex-1 flex-wrap items-center gap-2 text-sm">
                    <Select
                      aria-label="Rule about"
                      value={r.kind}
                      onChange={(e) => setRules((prev) => prev.map((x, j) => (j === i ? (e.target.value === 'event' ? newEventRule() : { kind: 'property', property: '', operator: 'equals', value: '' }) : x)))}
                      className="w-full sm:w-36"
                    >
                      <option value="event">Did an event</option>
                      <option value="property">Has a property</option>
                    </Select>
                    {r.kind === 'event' ? (
                      <>
                        <Input aria-label="Event" list="cohort-events" value={r.event ?? ''} onChange={(e) => update(i, { event: e.target.value })} placeholder="Event name" required className="min-w-40 flex-1" />
                        <span className="flex flex-wrap items-center gap-2">
                          at least
                          <Input aria-label="Times" type="number" min={1} value={r.min_count ?? 1} onChange={(e) => update(i, { min_count: Number(e.target.value) })} className="w-20" required />
                          {(r.min_count ?? 1) === 1 ? 'time' : 'times'} in the last
                          <Input aria-label="Days" type="number" min={1} max={365} value={r.days ?? 30} onChange={(e) => update(i, { days: Number(e.target.value) })} className="w-20" required />
                          days
                        </span>
                      </>
                    ) : (
                      <>
                        <Input aria-label="Property" list="cohort-properties" value={r.property ?? ''} onChange={(e) => update(i, { property: e.target.value })} placeholder="plan" required className="min-w-32 flex-1" />
                        <Select aria-label="Comparison" value={r.operator} onChange={(e) => update(i, { operator: e.target.value })} className="w-full sm:w-40">
                          {OPERATORS.map((o) => <option key={o.value} value={o.value}>{o.label}</option>)}
                        </Select>
                        {!OPERATORS.find((o) => o.value === r.operator)?.noValue && (
                          <Input aria-label="Value" value={String(r.value ?? '')} onChange={(e) => update(i, { value: e.target.value })} placeholder="pro" required className="min-w-32 flex-1" />
                        )}
                      </>
                    )}
                  </div>
                  {rules.length > 1 && <Button type="button" variant="ghost" size="icon" title="Remove this rule" onClick={() => setRules((prev) => prev.filter((_, j) => j !== i))}><X className="h-4 w-4" /></Button>}
                </div>
              ))}
            </div>
            <datalist id="cohort-events">{(names.data?.event_names ?? []).map((n) => <option key={n} value={n}>{eventLabel(n)}</option>)}</datalist>
            <datalist id="cohort-properties">{properties.map((n) => <option key={n} value={n} />)}</datalist>
            <Button type="button" variant="ghost" size="sm" className="mt-2" onClick={() => setRules((prev) => [...prev, newEventRule()])}><Plus className="h-3.5 w-3.5" /> Add a rule</Button>
          </div>
          {error && <p role="alert" className="text-sm text-negative">{error}</p>}
        </SheetBody>
        <SheetFooter>
          <Button type="button" variant="secondary" onClick={onDone}>Cancel</Button>
          <Button type="submit" disabled={saving}>Create cohort</Button>
        </SheetFooter>
      </form>
    </SheetContent>
  );
}
