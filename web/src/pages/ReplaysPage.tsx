import { lazy, Suspense, useCallback, useEffect, useMemo, useRef, useState } from 'react';
import { Link, Navigate, useParams, useSearchParams } from 'react-router-dom';
import { ArrowLeft, ChevronLeft, ChevronRight } from 'lucide-react';
import { api, type ReplayItem } from '@/lib/api';
import { clock, eventLabel, useItemRoute, usePageCounts, usePeople } from '@/lib/activity';
import { useProjectQuery } from '@/lib/query';
import { useProjectPath, useUrlState } from '@/lib/url';
import { cn, formatDateTime, formatDurationMs, formatRelativeTime } from '@/lib/utils';
import { useApp } from '@/context/AppContext';
import { RangePicker } from '@/components/RangePicker';
import { SearchInput } from '@/components/SearchInput';
import { Who } from '@/components/Who';
import type { ReplayMark } from '@/components/ReplayPlayer';
import { Badge, Card } from '@/components/ui/badge';
import { Button } from '@/components/ui/button';
import { EmptyState, ErrorState, PageHeader, SkeletonRows, Tabs } from '@/components/ui/page';
import { Switch } from '@/components/ui/switch';

const ReplayPlayer = lazy(() => import('@/components/ReplayPlayer').then((m) => ({ default: m.ReplayPlayer })));

export function ReplaysPage() {
  const { replayId } = useParams();
  const [params] = useSearchParams();
  const { href } = useItemRoute('replays');
  const old = params.get('replay_id'); // Links from before replays had a path.
  if (!replayId && old) return <Navigate to={href(old).replace(/[?&]replay_id=[^&]*/, '')} replace />;
  return replayId ? <Replay key={replayId} id={replayId} /> : <ReplayList />;
}

function useReplays() {
  const { range } = useApp();
  return useProjectQuery(['replays', range], (pid) => api.listReplays(pid, range));
}

function ReplayList() {
  const { currentProject } = useApp();
  const path = useProjectPath();
  const { open, href } = useItemRoute('replays');
  const [search, setSearch] = useUrlState<string>('q', '');
  const [errors, setErrors] = useUrlState<string>('errors', '');
  const q = useReplays();
  const all = q.data?.replays ?? [];
  const people = usePeople(all.map((r) => r.distinct_id));
  const pages = usePageCounts(all.map((r) => r.session_id));
  const text = search.toLowerCase();
  const shown = all.filter((r) => {
    if (errors && !r.has_errors) return false;
    const p = people.get(r.distinct_id);
    return !text || [p?.name, p?.email, r.distinct_id, r.session_id].some((v) => v?.toLowerCase().includes(text));
  });

  return (
    <>
      <PageHeader title="Session replays" description="Watch what people did, page by page. What they type is hidden." actions={<RangePicker />} />
      {currentProject && !currentProject.replay_enabled && (
        <p className="mb-4 rounded-lg bg-warning/12 px-4 py-2.5 text-sm">
          Recording is off for this project, so no new sessions are added. <Link to={path('settings')} className="link">Turn it on in Settings</Link>
        </p>
      )}
      <div className="mb-4 flex flex-wrap items-center gap-x-5 gap-y-3">
        <SearchInput label="Search by person or ID" value={search} onChange={setSearch} />
        <label className="flex cursor-pointer items-center gap-2 text-sm">
          <Switch checked={errors === '1'} onCheckedChange={(on) => setErrors(on ? '1' : null)} /> Only with errors
        </label>
        {q.data && <span className="ml-auto text-xs tabular-nums text-muted">{shown.length === 1 ? '1 session' : `${shown.length} sessions`}{all.length >= 100 && ', the latest 100'}</span>}
      </div>
      <Card className="overflow-hidden">
        {q.isError && !q.data ? (
          <ErrorState error={q.error} onRetry={q.refetch} />
        ) : !q.data ? (
          <SkeletonRows rows={10} />
        ) : all.length === 0 ? (
          <EmptyState title="No sessions recorded in this period" description={currentProject?.replay_enabled ? 'Sessions appear here a few seconds after someone opens your app with the Traction script.' : 'Turn on recording in Settings to start.'} />
        ) : shown.length === 0 ? (
          <EmptyState title="No session matches" action={<Button variant="secondary" asChild><Link to={path('replays')}>Show all sessions</Link></Button>} />
        ) : (
          <table className={cn('w-full table-fixed text-sm transition-opacity', q.isPlaceholderData && 'opacity-60')}>
            <thead className="table-head">
              <tr>
                <th className="px-4 py-2.5 font-medium">Person</th>
                <th className="hidden w-28 px-4 py-2.5 font-medium sm:table-cell" />
                <th className="hidden w-24 px-4 py-2.5 text-right font-medium sm:table-cell">Pages</th>
                <th className="w-24 px-4 py-2.5 text-right font-medium">Length</th>
                <th className="hidden w-36 px-4 py-2.5 text-right font-medium sm:table-cell">Started</th>
              </tr>
            </thead>
            <tbody className="divide-y divide-border">
              {shown.map((r) => (
                <tr key={r.id} onClick={() => open(r.id)} className="cursor-pointer transition-colors hover:bg-surface-elevated">
                  <td className="px-4 py-2.5">
                    <Link to={href(r.id)} state={{ fromList: true }} onClick={(e) => e.stopPropagation()} className="block truncate font-medium hover:text-accent">
                      <Who person={people.get(r.distinct_id)} distinctId={r.distinct_id} />
                    </Link>
                    <span className="mt-0.5 flex items-center gap-2 text-xs text-muted sm:hidden">
                      {formatRelativeTime(r.started_at)} {r.has_errors && <Badge variant="negative">Error</Badge>}
                    </span>
                  </td>
                  <td className="hidden px-4 py-2.5 sm:table-cell">{r.has_errors && <Badge variant="negative">Error</Badge>}</td>
                  <td className="hidden px-4 py-2.5 text-right tabular-nums text-muted sm:table-cell">{pages.get(r.session_id) ?? ''}</td>
                  <td className="whitespace-nowrap px-4 py-2.5 text-right tabular-nums">{formatDurationMs(r.duration_ms)}</td>
                  <td className="hidden whitespace-nowrap px-4 py-2.5 text-right text-xs tabular-nums text-muted sm:table-cell" title={formatDateTime(r.started_at)}>{formatRelativeTime(r.started_at)}</td>
                </tr>
              ))}
            </tbody>
          </table>
        )}
      </Card>
    </>
  );
}

// ---------------------------------------------------------------- One replay

interface Entry {
  at: number;
  kind: 'page' | 'event' | 'error' | 'console' | 'network';
  title: string;
  detail?: string;
  tag?: string;
  bad?: boolean;
}

interface CustomEvent {
  type?: number;
  timestamp?: number;
  data?: { tag?: string; payload?: Record<string, unknown> };
}

/** The console and network lines that the SDK records along with the page. */
function readLogs(events: unknown[], start: number) {
  const console_: Entry[] = [];
  const network: Entry[] = [];
  for (const raw of events as CustomEvent[]) {
    if (raw?.type !== 5) continue;
    const p = raw.data?.payload ?? {};
    const at = Math.max(0, Number(raw.timestamp ?? start) - start);
    if (raw.data?.tag === 'traction:console') {
      const level = String(p.level || 'log');
      console_.push({ at, kind: 'console', title: String(p.message ?? ''), tag: level, bad: level === 'error' });
    } else if (raw.data?.tag === 'traction:network') {
      const status = Number(p.status || 0);
      network.push({
        at,
        kind: 'network',
        title: String(p.url ?? ''),
        detail: `${String(p.method || 'GET')}, ${Number(p.duration_ms || 0)} ms${p.error ? `, ${String(p.error)}` : ''}`,
        tag: status ? String(status) : 'Failed',
        bad: Boolean(p.error) || status === 0 || status >= 400,
      });
    }
  }
  return { console_, network };
}

type Panel = 'activity' | 'console' | 'network';

function Replay({ id }: { id: string }) {
  const path = useProjectPath();
  const [params] = useSearchParams();
  const { href, close } = useItemRoute('replays');
  const q = useProjectQuery(['replay', id], (pid) => api.getReplay(pid, id), { keepPrevious: false });
  const tl = useProjectQuery(['replay-timeline', id], (pid) => api.replayTimeline(pid, id), { keepPrevious: false });
  const list = useReplays().data?.replays ?? [];
  const replay = q.data?.replay ?? list.find((r) => r.id === id);
  const people = usePeople(replay ? [replay.distinct_id] : []);
  const [panel, setPanel] = useState<Panel>('activity');
  const [time, setTime] = useState(0);
  const [seek, setSeek] = useState<{ at: number } | null>(null);
  const onTime = useCallback((ms: number) => setTime(ms), []);

  const events = q.data?.events;
  const start = useMemo(() => {
    const times = ((events ?? []) as CustomEvent[]).map((e) => Number(e?.timestamp)).filter((t) => t > 0);
    return times.length ? times.reduce((a, b) => Math.min(a, b)) : replay ? new Date(replay.started_at).getTime() : 0;
  }, [events, replay]);
  const { console_, network } = useMemo(() => readLogs(events ?? [], start), [events, start]);
  const activity = useMemo<Entry[]>(() => {
    const own = (tl.data?.timeline ?? []).map((ev): Entry => {
      const page = ev.event_name === '$pageview';
      return {
        at: Math.max(0, new Date(ev.timestamp).getTime() - start),
        kind: page ? 'page' : ev.event_name === '$exception' ? 'error' : 'event',
        title: page ? ev.pathname || '/' : eventLabel(ev.event_name),
        detail: ev.event_name === '$feature_flag_called' ? flagDetail(ev.properties_json) : undefined,
        tag: page ? 'Page' : undefined,
        bad: ev.event_name === '$exception',
      };
    });
    const errors = console_.filter((c) => c.bad).map((c): Entry => ({ ...c, kind: 'error', tag: 'Error' }));
    return [...own, ...errors].sort((a, b) => a.at - b.at);
  }, [tl.data, console_, start]);
  const marks = useMemo<ReplayMark[]>(
    () => activity.map((a) => ({ at: a.at, label: a.title, kind: a.kind === 'page' || a.kind === 'error' ? a.kind : 'event' })),
    [activity]
  );

  // A link to a moment opens a little before it, so what led there is seen.
  const wanted = Number(params.get('at'));
  const startAt = wanted > 0 && start ? Math.max(0, wanted - start - 5000) : 0;

  const index = list.findIndex((r) => r.id === id);
  const entries = panel === 'console' ? console_ : panel === 'network' ? network : activity;
  const who = replay && people.get(replay.distinct_id);
  const plain = (r: ReplayItem) => href(r.id).replace(/([?&])at=\d+&?/, '$1').replace(/[?&]$/, '');

  if (q.isError) {
    return (
      <>
        <PageHeader title="Session replay" actions={<Button variant="secondary" asChild><Link to={path('replays')}>All sessions</Link></Button>} />
        <Card><ErrorState error={q.error} onRetry={q.refetch} /></Card>
      </>
    );
  }

  return (
    <>
      <div className="mb-4 flex flex-wrap items-center gap-x-3 gap-y-2">
        <Button variant="ghost" size="icon" title="Back to all sessions" className="-ml-2" onClick={close}><ArrowLeft className="h-4 w-4" /></Button>
        <div className="min-w-0 flex-1">
          <h1 className="truncate text-xl font-semibold">
            {!replay ? 'Session replay' : who ? <Link to={path(`persons/${who.id}`)} className="hover:text-accent">{who.name}</Link> : <Who distinctId={replay.distinct_id} />}
          </h1>
          {replay && (
            <p className="flex flex-wrap items-center gap-x-2 text-sm text-muted">
              <span title={`Session ${replay.session_id}`}>{formatDateTime(replay.started_at)}</span>
              <span>{formatDurationMs(replay.duration_ms)} long</span>
              {replay.has_errors && <Badge variant="negative">Error</Badge>}
            </p>
          )}
        </div>
        {index >= 0 && list.length > 1 && (
          <div className="flex items-center gap-1">
            <NextLink to={index > 0 ? plain(list[index - 1]) : undefined} title="Newer session"><ChevronLeft className="h-4 w-4" /></NextLink>
            <NextLink to={index < list.length - 1 ? plain(list[index + 1]) : undefined} title="Older session"><ChevronRight className="h-4 w-4" /></NextLink>
          </div>
        )}
      </div>

      <div className="grid items-start gap-4 xl:grid-cols-[minmax(0,1fr)_20rem]">
        {events ? (
          <Suspense fallback={<PlayerSkeleton />}>
            <ReplayPlayer events={events} marks={marks} startAt={startAt} seek={seek} onTime={onTime} />
          </Suspense>
        ) : (
          <PlayerSkeleton />
        )}
        <Card className="flex flex-col overflow-hidden">
          <Tabs
            label="What happened in the session"
            value={panel}
            onChange={setPanel}
            className="px-4 pt-2"
            tabs={[
              { value: 'activity', label: 'Activity', count: activity.length },
              { value: 'console', label: 'Console', count: console_.length },
              { value: 'network', label: 'Network', count: network.length },
            ]}
          />
          {!events || !tl.data ? (
            tl.isError ? <ErrorState error={tl.error} onRetry={tl.refetch} /> : <SkeletonRows />
          ) : entries.length === 0 ? (
            <p className="px-6 py-10 text-center text-sm text-muted">
              {panel === 'activity' ? 'No events were sent in this session.' : panel === 'console' ? 'Nothing was written to the browser console, or console capture is off in Settings.' : 'No requests were made, or network capture is off in Settings.'}
            </p>
          ) : (
            <EntryList key={panel} entries={entries} time={time} onPick={(at) => setSeek({ at })} />
          )}
        </Card>
      </div>
    </>
  );
}

function flagDetail(json: string): string | undefined {
  try {
    const p = JSON.parse(json) as Record<string, unknown>;
    return `${String(p.$feature_flag)} is ${String(p.$feature_flag_response)}`;
  } catch {
    return undefined;
  }
}

function NextLink({ to, title, children }: { to?: string; title: string; children: React.ReactNode }) {
  if (!to) return <Button variant="secondary" size="icon" title={title} disabled>{children}</Button>;
  return <Button variant="secondary" size="icon" title={title} asChild><Link to={to} replace>{children}</Link></Button>;
}

/** What happened, in order. The row of the moment being played is marked and
 *  kept in view; any row takes the player there. */
function EntryList({ entries, time, onPick }: { entries: Entry[]; time: number; onPick: (at: number) => void }) {
  const box = useRef<HTMLOListElement>(null);
  let current = -1;
  entries.forEach((e, i) => { if (e.at <= time + 50) current = i; });

  useEffect(() => {
    const el = box.current;
    const row = el?.children[current] as HTMLElement | undefined;
    if (!el || !row || el.matches(':hover')) return;
    if (row.offsetTop < el.scrollTop || row.offsetTop + row.offsetHeight > el.scrollTop + el.clientHeight) {
      el.scrollTo({ top: row.offsetTop - el.clientHeight / 3 });
    }
  }, [current]);

  return (
    <ol ref={box} className="relative max-h-72 overflow-y-auto p-1.5 xl:max-h-[600px]">
      {entries.map((e, i) => (
        <li key={i}>
          <button
            type="button"
            aria-current={i === current ? 'true' : undefined}
            onClick={() => onPick(e.at)}
            className={cn('flex w-full items-baseline gap-3 rounded-md px-2.5 py-1.5 text-left text-sm transition-colors', i === current ? 'bg-primary/12 dark:bg-primary/25' : 'hover:bg-surface-elevated')}
          >
            <span className="w-9 shrink-0 text-right text-xs tabular-nums text-muted">{clock(e.at)}</span>
            <span className="min-w-0 flex-1">
              <span className={cn('block [overflow-wrap:anywhere]', e.bad && 'text-negative', e.kind === 'page' && 'font-medium')}>{e.title}</span>
              {e.detail && <span className="block text-xs text-muted [overflow-wrap:anywhere]">{e.detail}</span>}
            </span>
            {e.tag && <Badge variant={e.bad ? 'negative' : e.tag === 'warn' ? 'warning' : 'default'}>{e.tag}</Badge>}
          </button>
        </li>
      ))}
    </ol>
  );
}

function PlayerSkeleton() {
  return <div role="status" aria-label="Loading the recording" className="h-[min(62vh,620px)] animate-pulse rounded-xl border border-border bg-surface-elevated" />;
}
