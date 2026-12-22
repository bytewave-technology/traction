import { useState, type FormEvent } from 'react';
import { Link, useParams } from 'react-router-dom';
import { ChevronLeft, ChevronRight, CirclePlay, Upload } from 'lucide-react';
import { toast } from 'sonner';
import { api, type ErrorEvent, type ErrorFrame, type ErrorIssue } from '@/lib/api';
import { useItemRoute, usePeople } from '@/lib/activity';
import { useInvalidate, useProjectQuery } from '@/lib/query';
import { useProjectPath, useUrlState } from '@/lib/url';
import { cn, dateIn, formatBucket, formatDate, formatDateTime, formatNumber, formatRelativeTime } from '@/lib/utils';
import { useApp } from '@/context/AppContext';
import { CodeBlock } from '@/components/CodeBlock';
import { PropertyTable, SectionTitle } from '@/components/PropertyTable';
import { SearchInput } from '@/components/SearchInput';
import { Who } from '@/components/Who';
import { useProjectSettings } from '@/components/TimeZone';
import { TimeChart } from '@/components/charts/TimeChart';
import { Badge, Card } from '@/components/ui/badge';
import { Button } from '@/components/ui/button';
import { CopyButton } from '@/components/ui/copy-button';
import { Dialog, DialogContent, DialogDescription, DialogHeader, DialogTitle, SheetBody, SheetContent, SheetFooter, SheetHeader } from '@/components/ui/dialog';
import { Field, Input, Textarea } from '@/components/ui/input';
import { EmptyState, errorMessage, ErrorState, PageHeader, SkeletonRows, Tabs } from '@/components/ui/page';

type Status = ErrorIssue['status'];
type View = Status | 'all' | 'source-maps';

const DAYS = 30;

/** How often each error happened on each of the last 30 days. */
function useDailyCounts() {
  const zone = useProjectSettings()?.timezone;
  const q = useProjectQuery(
    ['error-days', zone],
    (pid) =>
      api.runSQL(
        pid,
        `SELECT issue_id, substr(local_time(timestamp, '${zone}'), 1, 10) AS day, COUNT(*) FROM error_events
         WHERE timestamp >= (strftime('%s', 'now') - ${DAYS * 86400}) * 1000
         GROUP BY issue_id, day`
      ),
    { enabled: Boolean(zone) }
  );
  const today = Date.parse(dateIn(zone ?? 'UTC', new Date()));
  const days = Array.from({ length: DAYS }, (_, i) => new Date(today - (DAYS - 1 - i) * 86_400_000).toISOString().slice(0, 10));
  const counts = new Map<string, number[]>();
  for (const [issue, day, n] of q.data?.rows ?? []) {
    const at = days.indexOf(String(day));
    if (at < 0) continue;
    const row = counts.get(String(issue)) ?? Array<number>(DAYS).fill(0);
    row[at] = Number(n);
    counts.set(String(issue), row);
  }
  // A cut-off answer would draw a wrong trend, so it draws none.
  return { days, counts, ready: Boolean(q.data) && !q.data?.truncated };
}

export function ErrorsPage() {
  const { issueId } = useParams();
  const [view, setView] = useUrlState<View>('status', 'open');
  const { close } = useItemRoute('errors');
  return (
    <>
      <PageHeader title="Errors" description="What broke in your app, grouped by cause, with who it reached and what they were doing." />
      <Tabs
        label="Errors by status"
        value={view}
        onChange={setView}
        className="mb-4"
        tabs={[
          { value: 'open', label: 'Open' },
          { value: 'resolved', label: 'Resolved' },
          { value: 'ignored', label: 'Ignored' },
          { value: 'all', label: 'All' },
          { value: 'source-maps', label: 'Source maps' },
        ]}
      />
      {view === 'source-maps' ? <SourceMaps /> : <Issues status={view} />}
      <Dialog open={Boolean(issueId)} onOpenChange={(o) => !o && close()}>
        {issueId && <IssueSheet key={issueId} id={issueId} onClose={close} />}
      </Dialog>
    </>
  );
}

const EMPTY: Record<Exclude<View, 'source-maps'>, [string, string]> = {
  open: ['No open errors', 'Errors that your app doesn’t catch show up here on their own, once the Traction script is on the page.'],
  resolved: ['Nothing resolved yet', 'Resolve an error once its fix is out. It moves back to Open if it happens again.'],
  ignored: ['Nothing ignored', 'Ignore errors that you can’t or won’t fix, such as those of browser extensions.'],
  all: ['No errors', 'Errors that your app doesn’t catch show up here on their own, once the Traction script is on the page.'],
};

function Issues({ status }: { status: Exclude<View, 'source-maps'> }) {
  const [search, setSearch] = useUrlState<string>('q', '');
  const { open, href } = useItemRoute('errors');
  const q = useProjectQuery(['errors', status, search], (pid) => api.listErrors(pid, status, search));
  const { counts, ready } = useDailyCounts();
  const issues = q.data?.issues ?? [];

  return (
    <>
      <SearchInput label="Search by message, type or file" value={search} onChange={setSearch} className="mb-4 sm:w-80" />
      <Card className="overflow-hidden">
        {q.isError && !q.data ? (
          <ErrorState error={q.error} onRetry={q.refetch} />
        ) : !q.data ? (
          <SkeletonRows />
        ) : issues.length === 0 ? (
          search ? <EmptyState title="No error matches" /> : <EmptyState title={EMPTY[status][0]} description={EMPTY[status][1]} />
        ) : (
          <table className={cn('w-full table-fixed text-sm transition-opacity', q.isPlaceholderData && 'opacity-60')}>
            <thead className="table-head">
              <tr>
                <th className="px-4 py-2.5 font-medium">Error</th>
                <th className="hidden w-40 px-4 py-2.5 font-medium lg:table-cell">Last 30 days</th>
                <th className="w-20 px-4 py-2.5 text-right font-medium sm:w-24">Times</th>
                <th className="hidden w-24 px-4 py-2.5 text-right font-medium sm:table-cell">People</th>
                <th className="hidden w-28 px-4 py-2.5 text-right font-medium md:table-cell">Last seen</th>
              </tr>
            </thead>
            <tbody className="divide-y divide-border">
              {issues.map((iss) => (
                <tr key={iss.id} onClick={() => open(iss.id)} className="cursor-pointer transition-colors hover:bg-surface-elevated">
                  <td className="px-4 py-3">
                    <Link to={href(iss.id)} state={{ fromList: true }} onClick={(e) => e.stopPropagation()} className="line-clamp-2 font-medium [overflow-wrap:anywhere] hover:text-accent">
                      {iss.title || iss.type}
                    </Link>
                    <span className="mt-0.5 flex min-w-0 items-center gap-2 text-xs text-muted">
                      {status === 'all' && <StatusBadge status={iss.status} />}
                      <span className="truncate" title={iss.culprit}>{[iss.type, iss.culprit].filter(Boolean).join(' in ')}</span>
                      <span className="ml-auto shrink-0 tabular-nums md:hidden" title={formatDateTime(iss.last_seen_at)}>{formatRelativeTime(iss.last_seen_at)}</span>
                    </span>
                  </td>
                  <td className="hidden px-4 py-3 lg:table-cell">{ready && <Spark values={counts.get(iss.id)} />}</td>
                  <td className="px-4 py-3 text-right tabular-nums">{formatNumber(iss.occurrences)}</td>
                  <td className="hidden px-4 py-3 text-right tabular-nums sm:table-cell">{formatNumber(iss.affected_users)}</td>
                  <td className="hidden whitespace-nowrap px-4 py-3 text-right text-xs tabular-nums text-muted md:table-cell" title={formatDateTime(iss.last_seen_at)}>{formatRelativeTime(iss.last_seen_at)}</td>
                </tr>
              ))}
            </tbody>
          </table>
        )}
      </Card>
    </>
  );
}

function StatusBadge({ status }: { status: Status }) {
  return <Badge variant={status === 'open' ? 'negative' : status === 'resolved' ? 'positive' : 'default'}>{status === 'open' ? 'Open' : status === 'resolved' ? 'Resolved' : 'Ignored'}</Badge>;
}

function Spark({ values }: { values?: number[] }) {
  if (!values) return <span className="text-xs text-subtle">None</span>;
  const max = Math.max(...values);
  return (
    <svg viewBox="0 0 120 28" className="h-7 w-[120px]" role="img" aria-label={`Up to ${max} a day in the last 30 days`}>
      <line x1="0" x2="120" y1="27.5" y2="27.5" stroke="var(--border-strong)" />
      {values.map((v, i) => v > 0 && <rect key={i} x={i * 4} width={3} y={27 - Math.max(2, (v / max) * 25)} height={Math.max(2, (v / max) * 25)} fill="var(--series-1)" />)}
    </svg>
  );
}

// ---------------------------------------------------------------- One error

function IssueSheet({ id, onClose }: { id: string; onClose: () => void }) {
  const { currentProject, currentOrg } = useApp();
  const path = useProjectPath();
  const invalidate = useInvalidate();
  const q = useProjectQuery(['error', id], (pid) => api.getError(pid, id), { keepPrevious: false });
  const { days, counts, ready } = useDailyCounts();
  const [at, setAt] = useState(0);
  const [saving, setSaving] = useState(false);
  const people = usePeople((q.data?.events ?? []).map((e) => e.distinct_id));

  if (q.isError) return <SheetContent className="max-w-2xl"><SheetHeader title="Error" /><ErrorState error={q.error} onRetry={q.refetch} /></SheetContent>;
  if (!q.data) return <SheetContent className="max-w-2xl"><SheetHeader title="Loading…" /><SkeletonRows /></SheetContent>;

  const { issue, events } = q.data;
  const ev = events[at];
  const daily = counts.get(issue.id);
  const releases = [...new Set([issue.release, ...events.map((e) => e.release)].filter(Boolean))];
  const flags = Object.entries(issue.flag_correlation ?? {});

  const setStatus = async (status: Status) => {
    if (!currentProject) return;
    const before = issue.status;
    const apply = async (s: Status) => {
      await api.updateErrorStatus(currentProject.id, issue.id, s);
      invalidate('errors');
      invalidate('error', id);
    };
    setSaving(true);
    try {
      await apply(status);
      toast.success(status === 'open' ? 'Error reopened' : status === 'resolved' ? 'Error resolved' : 'Error ignored', {
        action: { label: 'Undo', onClick: () => apply(before).catch((e) => toast.error(errorMessage(e))) },
      });
      onClose();
    } catch (e) {
      toast.error(errorMessage(e));
    } finally {
      setSaving(false);
    }
  };

  return (
    <SheetContent className="max-w-2xl">
      <SheetHeader
        title={issue.title || issue.type}
        description={
          <span className="flex flex-wrap items-center gap-x-2 gap-y-1">
            <StatusBadge status={issue.status} />
            <span className="[overflow-wrap:anywhere]">{[issue.type, issue.culprit].filter(Boolean).join(' in ')}</span>
          </span>
        }
      />
      <SheetBody>
        <dl className="grid grid-cols-2 gap-x-6 gap-y-3 sm:grid-cols-4">
          <Fact name="Times" value={issue.occurrences.toLocaleString('en-US')} />
          <Fact name="People" value={issue.affected_users.toLocaleString('en-US')} />
          <Fact name="First seen" value={formatRelativeTime(issue.first_seen_at)} title={formatDateTime(issue.first_seen_at)} />
          <Fact name="Last seen" value={formatRelativeTime(issue.last_seen_at)} title={formatDateTime(issue.last_seen_at)} />
        </dl>
        {ready && daily && (
          <TimeChart
            className="mt-4"
            label="Times it happened each day"
            kind="bar"
            height={130}
            labels={days.map((d) => formatBucket(d))}
            tooltipLabels={days.map((d) => formatBucket(d, true))}
            series={[{ key: 'times', name: 'Times', values: daily }]}
          />
        )}
        {releases.length > 0 && (
          <p className="mt-4 text-sm"><span className="text-muted">{releases.length === 1 ? 'Release' : 'Releases'}</span> {releases.join(', ')}</p>
        )}

        {flags.length > 0 && (
          <>
            <SectionTitle>Feature flags that were on</SectionTitle>
            <p className="mb-2 text-sm text-muted">What each person who hit this had{events.length < issue.occurrences && `, in the latest ${events.length}`}. A flag near 100% is worth a look.</p>
            <ul className="divide-y divide-border rounded-lg border border-border">
              {flags.flatMap(([key, variants]) =>
                Object.entries(variants).sort((a, b) => b[1] - a[1]).map(([variant, n]) => (
                  <li key={`${key}:${variant}`} className="flex items-center gap-3 px-3 py-2 text-sm">
                    <Link to={path(`flags/${encodeURIComponent(key)}`)} className="link min-w-0 flex-1 truncate">{key}</Link>
                    {variant !== 'true' && <Badge>{variant === 'false' ? 'Off' : variant}</Badge>}
                    <span aria-hidden="true" className="h-1.5 w-20 overflow-hidden rounded-full bg-secondary"><span className="block h-full bg-primary" style={{ width: `${(n / Math.max(1, events.length)) * 100}%` }} /></span>
                    <span className="w-10 text-right text-xs tabular-nums">{Math.round((n / Math.max(1, events.length)) * 100)}%</span>
                  </li>
                ))
              )}
            </ul>
          </>
        )}

        {ev && (
          <>
            <SectionTitle
              action={
                events.length > 1 && (
                  <span className="flex items-center gap-1 text-xs tabular-nums text-muted">
                    <Button variant="ghost" size="icon" title="Newer" disabled={at === 0} onClick={() => setAt((i) => i - 1)}><ChevronLeft className="h-4 w-4" /></Button>
                    {at + 1} of {events.length}
                    <Button variant="ghost" size="icon" title="Older" disabled={at === events.length - 1} onClick={() => setAt((i) => i + 1)}><ChevronRight className="h-4 w-4" /></Button>
                  </span>
                )
              }
            >
              {at === 0 ? 'Latest time it happened' : 'One time it happened'}
            </SectionTitle>
            {ev.replay_id && (
              <Button asChild className="mb-4 w-full">
                <Link to={path(`replays/${ev.replay_id}?at=${new Date(ev.timestamp).getTime()}`)}><CirclePlay className="h-4 w-4" /> Watch it happen in the session replay</Link>
              </Button>
            )}
            <Occurrence ev={ev} person={people.get(ev.distinct_id)} />
          </>
        )}
      </SheetBody>
      {currentOrg?.role !== 'viewer' && (
        <SheetFooter>
          {issue.status === 'open' ? (
            <>
              <Button variant="secondary" disabled={saving} onClick={() => setStatus('ignored')}>Ignore</Button>
              <Button disabled={saving} onClick={() => setStatus('resolved')}>Resolve</Button>
            </>
          ) : (
            <Button disabled={saving} onClick={() => setStatus('open')}>Reopen</Button>
          )}
        </SheetFooter>
      )}
    </SheetContent>
  );
}

function Fact({ name, value, title }: { name: string; value: string; title?: string }) {
  return (
    <div title={title}>
      <dt className="text-xs text-muted">{name}</dt>
      <dd className="mt-0.5 text-base font-semibold tabular-nums">{value}</dd>
    </div>
  );
}

function Occurrence({ ev, person }: { ev: ErrorEvent; person?: Parameters<typeof Who>[0]['person'] }) {
  const path = useProjectPath();
  return (
    <>
      <PropertyTable
        rows={[
          { name: 'When', value: ev.timestamp, show: `${formatDateTime(ev.timestamp)} (${formatRelativeTime(ev.timestamp)})` },
          { name: 'Person', value: ev.distinct_id, show: person ? <Link to={path(`persons/${person.id}`)} className="link">{person.name}</Link> : <Who distinctId={ev.distinct_id} /> },
          { name: 'Page', value: ev.url },
          { name: 'Browser', value: [ev.browser, ev.os].filter(Boolean).join(', ') },
          { name: 'Release', value: ev.release },
        ].filter((r) => r.name === 'Person' || r.value)}
      />
      {(ev.stack_trace || (ev.frames?.length ?? 0) > 0) && <Stack ev={ev} />}
    </>
  );
}

const isLibrary = (f: ErrorFrame) => /node_modules|^webpack|^internal|^chrome-extension/.test(f.filename);

/** The calls that led to the error, with runs of library code folded away. */
function Stack({ ev }: { ev: ErrorEvent }) {
  const frames = ev.frames ?? [];
  const [all, setAll] = useState(false);
  const [raw, setRaw] = useState(frames.length === 0);
  const hidden = frames.filter(isLibrary).length;
  const shown = all || hidden === frames.length ? frames : frames.filter((f) => !isLibrary(f));

  return (
    <>
      <SectionTitle
        action={
          <span className="flex items-center gap-1">
            {frames.length > 0 && ev.stack_trace && <Button variant="ghost" size="sm" onClick={() => setRaw((v) => !v)}>{raw ? 'Show as a list' : 'Show as text'}</Button>}
            {!raw && <CopyButton text={ev.stack_trace || frames.map((f) => `at ${f.function} (${f.filename}:${f.line}:${f.col})`).join('\n')} label="Copy" showText />}
          </span>
        }
      >
        Stack trace
      </SectionTitle>
      {raw ? (
        <CodeBlock code={ev.stack_trace} file="Stack trace" />
      ) : (
        <ol className="divide-y divide-border rounded-lg border border-border">
          {shown.map((f, i) => (
            <li key={i} className={cn('px-3 py-2 text-sm', isLibrary(f) && 'text-muted')}>
              <code className="block [overflow-wrap:anywhere]">{f.function || 'anonymous function'}</code>
              <code className="mt-0.5 block text-xs text-muted [overflow-wrap:anywhere]">{f.filename}:{f.line}{f.col ? `:${f.col}` : ''}</code>
            </li>
          ))}
          {hidden > 0 && hidden < frames.length && (
            <li>
              <button type="button" onClick={() => setAll((v) => !v)} className="w-full px-3 py-2 text-left text-xs text-accent hover:bg-surface-elevated">
                {all ? 'Hide library code' : `Show ${hidden} more ${hidden === 1 ? 'line' : 'lines'} from libraries`}
              </button>
            </li>
          )}
        </ol>
      )}
    </>
  );
}

// ---------------------------------------------------------------- Source maps

function SourceMaps() {
  const { currentOrg } = useApp();
  const [release, setRelease] = useUrlState<string>('release', '');
  const [uploading, setUploading] = useState(false);
  const q = useProjectQuery(['source-maps', release], (pid) => api.listSourceMaps(pid, release));
  const maps = q.data?.source_maps ?? [];
  const add = currentOrg?.role !== 'viewer' && <Button onClick={() => setUploading(true)}><Upload className="h-4 w-4" /> Upload a source map</Button>;

  return (
    <>
      {(maps.length > 0 || release) && (
        <div className="mb-4 flex flex-wrap items-center justify-between gap-3">
          <SearchInput label="Search by release" value={release} onChange={setRelease} />
          {add}
        </div>
      )}
      <Card className="overflow-hidden">
        {q.isError && !q.data ? (
          <ErrorState error={q.error} onRetry={q.refetch} />
        ) : !q.data ? (
          <SkeletonRows rows={3} />
        ) : maps.length === 0 ? (
          release ? (
            <EmptyState title="No source map for this release" />
          ) : (
            <EmptyState title="No source maps yet" description="Upload the .map files of your build, and stack traces show your own files and lines rather than the minified ones." action={add} />
          )
        ) : (
          <table className="w-full table-fixed text-sm">
            <thead className="table-head">
              <tr>
                <th className="px-4 py-2.5 font-medium">File</th>
                <th className="px-4 py-2.5 font-medium">Release</th>
                <th className="hidden w-28 px-4 py-2.5 text-right font-medium sm:table-cell">Size</th>
                <th className="hidden w-32 px-4 py-2.5 text-right font-medium sm:table-cell">Uploaded</th>
              </tr>
            </thead>
            <tbody className="divide-y divide-border">
              {maps.map((m) => (
                <tr key={m.id}>
                  <td className="truncate px-4 py-2.5 font-medium" title={m.filename}>{m.filename}</td>
                  <td className="truncate px-4 py-2.5 text-muted">{m.release}</td>
                  <td className="hidden px-4 py-2.5 text-right tabular-nums text-muted sm:table-cell">{(m.size_bytes / 1024).toLocaleString('en-US', { maximumFractionDigits: 1 })} KB</td>
                  <td className="hidden px-4 py-2.5 text-right text-xs text-muted sm:table-cell" title={formatDateTime(m.created_at)}>{formatDate(m.created_at)}</td>
                </tr>
              ))}
            </tbody>
          </table>
        )}
      </Card>
      <Dialog open={uploading} onOpenChange={setUploading}>{uploading && <UploadDialog onDone={() => setUploading(false)} />}</Dialog>
    </>
  );
}

function UploadDialog({ onDone }: { onDone: () => void }) {
  const { currentProject } = useApp();
  const invalidate = useInvalidate();
  const [release, setRelease] = useState('');
  const [filename, setFilename] = useState('');
  const [content, setContent] = useState('');
  const [paste, setPaste] = useState(false);
  const [error, setError] = useState('');
  const [saving, setSaving] = useState(false);

  const submit = async (e: FormEvent) => {
    e.preventDefault();
    if (!currentProject) return;
    setSaving(true);
    setError('');
    try {
      await api.uploadSourceMap(currentProject.id, { release: release.trim(), filename: filename.trim(), content });
      invalidate('source-maps');
      toast.success('Source map uploaded');
      onDone();
    } catch (err) {
      setError(errorMessage(err));
    } finally {
      setSaving(false);
    }
  };

  return (
    <DialogContent>
      <DialogHeader>
        <DialogTitle>Upload a source map</DialogTitle>
        <DialogDescription>It is used for errors of the same release.</DialogDescription>
      </DialogHeader>
      <form onSubmit={submit} className="space-y-4">
        {paste ? (
          <Field label="Contents of the file">
            <Textarea rows={6} value={content} onChange={(e) => setContent(e.target.value)} required className="font-mono text-xs" />
          </Field>
        ) : (
          <Field label="File">
            <input
              type="file"
              accept=".map,.json,application/json"
              required
              onChange={async (e) => {
                const file = e.target.files?.[0];
                if (!file) return;
                if (!filename.trim()) setFilename(file.name);
                setContent(await file.text());
              }}
              className="block w-full text-sm text-muted file:mr-3 file:h-9 file:cursor-pointer file:rounded-lg file:border file:border-solid file:border-border-strong file:bg-surface file:px-3.5 file:text-sm file:font-medium file:text-foreground"
            />
          </Field>
        )}
        <button type="button" className="link text-xs" onClick={() => { setPaste((v) => !v); setContent(''); }}>{paste ? 'Choose a file instead' : 'Paste its contents instead'}</button>
        <Field label="Release" hint="The same text you give the script as data-release"><Input value={release} onChange={(e) => setRelease(e.target.value)} placeholder="web@4.12.0" required /></Field>
        <Field label="File name"><Input value={filename} onChange={(e) => setFilename(e.target.value)} placeholder="app.min.js.map" required /></Field>
        {error && <p role="alert" className="text-sm text-negative">{error}</p>}
        <div className="flex justify-end gap-2 pt-1">
          <Button type="button" variant="secondary" onClick={onDone}>Cancel</Button>
          <Button type="submit" disabled={saving || !content.trim()}>{saving ? 'Uploading…' : 'Upload'}</Button>
        </div>
      </form>
    </DialogContent>
  );
}
