import { useCallback, useEffect, useMemo, useState } from 'react';
import { useSearchParams } from 'react-router-dom';
import { AlertTriangle, Clock, Globe, PlaySquare, RefreshCw, Search, Terminal, User } from 'lucide-react';
import { api, type ReplayItem } from '@/lib/api';
import { useApp } from '@/context/AppContext';
import { formatDurationMs, formatRelativeTime } from '@/lib/utils';
import { Button } from '@/components/ui/button';
import { Input } from '@/components/ui/input';
import { Switch } from '@/components/ui/switch';
import { Badge, Card } from '@/components/ui/badge';
import { ReplayPlayer } from '@/components/ReplayPlayer';

interface CustomRRWebEvent {
  type?: number;
  timestamp?: number;
  data?: {
    tag?: string;
    payload?: Record<string, unknown>;
  };
}

interface ConsoleEntry {
  level: string;
  message: string;
  timestamp: number;
}

interface NetworkEntry {
  method: string;
  url: string;
  status: number;
  duration_ms: number;
  error?: string;
  timestamp: number;
}

export function ReplaysPage() {
  const { currentProject, range } = useApp();
  const [searchParams] = useSearchParams();
  const deepReplayId = searchParams.get('replay_id') || '';

  const [replays, setReplays] = useState<ReplayItem[]>([]);
  const [loading, setLoading] = useState(true);
  const [selected, setSelected] = useState<ReplayItem | null>(null);
  const [replayEvents, setReplayEvents] = useState<unknown[]>([]);
  const [timeline, setTimeline] = useState<{ id: string; event_name: string; pathname: string; properties_json: string; timestamp: string }[]>([]);
  const [loadingPlayer, setLoadingPlayer] = useState(false);

  const [search, setSearch] = useState('');
  const [errorsOnly, setErrorsOnly] = useState(false);
  const [detailTab, setDetailTab] = useState<'timeline' | 'console' | 'network'>('timeline');
  const [jumpTo, setJumpTo] = useState<{ offsetMs: number; seq: number } | null>(null);

  const selectReplay = useCallback(async (item: ReplayItem) => {
    if (!currentProject) return;
    setSelected(item);
    setJumpTo(null);
    setLoadingPlayer(true);
    try {
      const [res, tl] = await Promise.all([
        api.getReplay(currentProject.id, item.id),
        api.replayTimeline(currentProject.id, item.id).catch(() => ({ timeline: [] })),
      ]);
      setReplayEvents(res.events || []);
      setTimeline(tl.timeline || []);
    } finally {
      setLoadingPlayer(false);
    }
  }, [currentProject]);

  const loadList = useCallback(async () => {
    if (!currentProject) return;
    setLoading(true);
    try {
      const res = await api.listReplays(currentProject.id, range);
      const list = res.replays || [];
      setReplays(list);
      if (deepReplayId) {
        const match = list.find((r) => r.id === deepReplayId);
        if (match) {
          selectReplay(match);
          return;
        }
        // Fallback: load directly even if outside current list window
        try {
          const direct = await api.getReplay(currentProject.id, deepReplayId);
          const tl = await api.replayTimeline(currentProject.id, deepReplayId).catch(() => ({ timeline: [] }));
          setSelected(direct.replay);
          setReplayEvents(direct.events || []);
          setTimeline(tl.timeline || []);
          return;
        } catch {
          // fall through to default selection
        }
      }
      if (list.length > 0) {
        selectReplay(list[0]);
      } else {
        setSelected(null);
        setReplayEvents([]);
        setTimeline([]);
      }
    } finally {
      setLoading(false);
    }
  }, [currentProject, range, deepReplayId, selectReplay]);

  useEffect(() => {
    setSelected(null);
    setReplayEvents([]);
    loadList();
  }, [loadList]);

  const filteredReplays = useMemo(() => {
    const q = search.trim().toLowerCase();
    return replays.filter((r) => {
      if (errorsOnly && !r.has_errors) return false;
      if (!q) return true;
      return r.distinct_id.toLowerCase().includes(q) || r.session_id.toLowerCase().includes(q);
    });
  }, [replays, search, errorsOnly]);

  const { baseTs, consoleEntries, networkEntries } = useMemo(() => {
    let firstTs = 0;
    const cons: ConsoleEntry[] = [];
    const nets: NetworkEntry[] = [];
    for (const raw of replayEvents) {
      const ev = raw as CustomRRWebEvent;
      if (typeof ev?.timestamp === 'number' && ev.timestamp > 0 && (firstTs === 0 || ev.timestamp < firstTs)) {
        firstTs = ev.timestamp;
      }
      if (ev?.type === 5 && ev.data?.tag === 'traction:console') {
        const p = ev.data.payload || {};
        cons.push({
          level: String(p.level || 'log'),
          message: String(p.message || ''),
          timestamp: Number(ev.timestamp || 0),
        });
      } else if (ev?.type === 5 && ev.data?.tag === 'traction:network') {
        const p = ev.data.payload || {};
        nets.push({
          method: String(p.method || 'GET'),
          url: String(p.url || ''),
          status: Number(p.status || 0),
          duration_ms: Number(p.duration_ms || 0),
          error: p.error ? String(p.error) : undefined,
          timestamp: Number(ev.timestamp || 0),
        });
      }
    }
    if (firstTs === 0 && selected?.started_at) {
      firstTs = new Date(selected.started_at).getTime();
    }
    return { baseTs: firstTs, consoleEntries: cons, networkEntries: nets };
  }, [replayEvents, selected]);

  const jumpToTimestamp = (tsMs: number) => {
    if (!baseTs || !tsMs) return;
    const offsetMs = Math.max(0, tsMs - baseTs);
    setJumpTo((prev) => ({ offsetMs, seq: (prev?.seq ?? 0) + 1 }));
  };

  if (!currentProject) return null;

  return (
    <div className="space-y-5">
      <div className="flex flex-wrap items-center justify-between gap-3">
        <div>
          <h1 className="text-base font-semibold tracking-tight text-foreground">Session Replays</h1>
          <p className="text-xs text-muted">
            On-demand rrweb DOM recordings compressed with gzip. Replay recording is currently{' '}
            <span className={currentProject.replay_enabled ? 'text-positive font-medium' : 'text-muted'}>
              {currentProject.replay_enabled ? 'enabled' : 'disabled'}
            </span>{' '}
            for this project.
          </p>
        </div>
        <Button variant="secondary" size="sm" onClick={loadList} disabled={loading}>
          <RefreshCw className={`h-3.5 w-3.5 ${loading ? 'animate-spin' : ''}`} />
          Refresh
        </Button>
      </div>

      {replays.length === 0 && !selected ? (
        <Card className="p-10 text-center">
          <PlaySquare className="mx-auto h-7 w-7 text-subtle" />
          <h2 className="mt-3 text-sm font-medium text-foreground">No recorded sessions yet</h2>
          <p className="mx-auto mt-1 max-w-md text-xs text-muted">
            When users visit a page running <code className="font-mono text-foreground">/sdk.js</code>{' '}
            with Session Replay enabled, DOM snapshots are compressed and streamed here automatically.
          </p>
        </Card>
      ) : (
        <div className="grid gap-4 lg:grid-cols-12">
          {/* Session List */}
          <Card className="lg:col-span-4 overflow-hidden flex flex-col">
            <div className="border-b border-border bg-surface-elevated p-3 space-y-2">
              <div className="flex items-center justify-between text-[11px] font-medium text-muted">
                <span>Sessions ({filteredReplays.length}/{replays.length})</span>
                <label className="flex items-center gap-1.5 cursor-pointer">
                  <span>Errors only</span>
                  <Switch checked={errorsOnly} onCheckedChange={setErrorsOnly} />
                </label>
              </div>
              <div className="relative">
                <Search className="pointer-events-none absolute left-2.5 top-2 h-3.5 w-3.5 text-subtle" />
                <Input
                  value={search}
                  onChange={(e) => setSearch(e.target.value)}
                  placeholder="Search user or session ID…"
                  className="h-8 pl-8 font-mono text-xs"
                />
              </div>
            </div>
            <div className="max-h-[560px] divide-y divide-border overflow-y-auto">
              {filteredReplays.length === 0 ? (
                <div className="p-6 text-center text-xs text-subtle">No matching sessions.</div>
              ) : (
                filteredReplays.map((rep) => (
                  <button
                    key={rep.id}
                    type="button"
                    onClick={() => selectReplay(rep)}
                    className={`w-full px-3.5 py-3 text-left transition-colors hover:bg-surface-elevated/70 ${
                      selected?.id === rep.id ? 'bg-primary/10 border-l-2 border-l-primary' : ''
                    }`}
                  >
                    <div className="flex items-center justify-between gap-2">
                      <span className="flex items-center gap-1.5 truncate font-mono text-xs text-foreground">
                        <User className="h-3 w-3 text-subtle shrink-0" />
                        <span className="truncate">{rep.distinct_id}</span>
                      </span>
                      {rep.has_errors && (
                        <Badge variant="negative" className="shrink-0">
                          <AlertTriangle className="h-2.5 w-2.5" />
                          Error
                        </Badge>
                      )}
                    </div>
                    <div className="mt-1.5 flex items-center justify-between font-mono text-[11px] text-muted">
                      <span className="inline-flex items-center gap-1 tabular-nums">
                        <Clock className="h-3 w-3 text-subtle" />
                        {formatDurationMs(rep.duration_ms)}
                      </span>
                      <span>{rep.events_count} snaps</span>
                      <span className="text-subtle">{formatRelativeTime(rep.started_at)}</span>
                    </div>
                  </button>
                ))
              )}
            </div>
          </Card>

          {/* Player Panel */}
          <Card className="lg:col-span-8 p-4">
            {selected ? (
              <div className="space-y-4">
                <div className="flex flex-wrap items-center justify-between gap-2 border-b border-border pb-3">
                  <div>
                    <div className="font-mono text-xs font-semibold text-foreground">
                      {selected.distinct_id}
                    </div>
                    <div className="font-mono text-[11px] text-muted">
                      Session {selected.session_id} • {new Date(selected.started_at).toLocaleString()}
                    </div>
                  </div>
                  <div className="flex items-center gap-2">
                    <Badge>{formatDurationMs(selected.duration_ms)}</Badge>
                    {selected.has_errors && <Badge variant="negative">Console/JS Error</Badge>}
                  </div>
                </div>

                {loadingPlayer ? (
                  <div className="flex h-72 items-center justify-center text-xs text-muted">
                    Decompressing replay stream...
                  </div>
                ) : (
                  <div className="space-y-4">
                    <ReplayPlayer events={replayEvents} jumpTo={jumpTo} />

                    <div className="rounded-md border border-border bg-background p-3 space-y-2.5">
                      <div className="flex flex-wrap items-center justify-between gap-2">
                        <div className="seg-group">
                          <button
                            type="button"
                            onClick={() => setDetailTab('timeline')}
                            className={`seg-pill ${detailTab === 'timeline' ? 'seg-pill-active' : 'seg-pill-idle'}`}
                          >
                            <Clock className="h-3 w-3" /> Timeline ({timeline.length})
                          </button>
                          <button
                            type="button"
                            onClick={() => setDetailTab('console')}
                            className={`seg-pill ${detailTab === 'console' ? 'seg-pill-active' : 'seg-pill-idle'}`}
                          >
                            <Terminal className="h-3 w-3" /> Console ({consoleEntries.length})
                          </button>
                          <button
                            type="button"
                            onClick={() => setDetailTab('network')}
                            className={`seg-pill ${detailTab === 'network' ? 'seg-pill-active' : 'seg-pill-idle'}`}
                          >
                            <Globe className="h-3 w-3" /> Network ({networkEntries.length})
                          </button>
                        </div>
                        <span className="text-[10px] text-subtle">Click any row to jump player</span>
                      </div>

                      {detailTab === 'timeline' && (
                        timeline.length === 0 ? (
                          <div className="py-4 text-center text-xs text-subtle">No tracked events for this session.</div>
                        ) : (
                          <div className="max-h-52 space-y-1 overflow-y-auto font-mono text-[11px]">
                            {timeline.map((ev) => {
                              const ts = new Date(ev.timestamp).getTime();
                              return (
                                <button
                                  key={ev.id}
                                  type="button"
                                  onClick={() => jumpToTimestamp(ts)}
                                  className="flex w-full items-center justify-between gap-2 rounded bg-surface px-2 py-1 text-left hover:bg-surface-elevated"
                                >
                                  <span className="truncate">
                                    <span className={ev.event_name === '$feature_flag_called' ? 'text-primary' : 'text-foreground'}>
                                      {ev.event_name}
                                    </span>{' '}
                                    <span className="text-muted">{ev.pathname}</span>
                                  </span>
                                  <span className="shrink-0 text-[10px] text-subtle tabular-nums">
                                    {baseTs > 0 && ts >= baseTs ? `+${formatDurationMs(ts - baseTs)}` : new Date(ev.timestamp).toLocaleTimeString()}
                                  </span>
                                </button>
                              );
                            })}
                          </div>
                        )
                      )}

                      {detailTab === 'console' && (
                        consoleEntries.length === 0 ? (
                          <div className="py-4 text-center text-xs text-subtle">
                            No console logs captured (enable &ldquo;Capture console&rdquo; in Project Settings).
                          </div>
                        ) : (
                          <div className="max-h-52 space-y-1 overflow-y-auto font-mono text-[11px]">
                            {consoleEntries.map((c, idx) => (
                              <button
                                key={idx}
                                type="button"
                                onClick={() => jumpToTimestamp(c.timestamp)}
                                className="flex w-full items-start justify-between gap-2 rounded bg-surface px-2 py-1 text-left hover:bg-surface-elevated"
                              >
                                <span className="flex items-start gap-2 min-w-0">
                                  <Badge
                                    variant={c.level === 'error' ? 'negative' : c.level === 'warn' ? 'primary' : 'default'}
                                    className="shrink-0 text-[9px] uppercase"
                                  >
                                    {c.level}
                                  </Badge>
                                  <span className="break-all text-foreground">{c.message}</span>
                                </span>
                                <span className="shrink-0 text-[10px] text-subtle tabular-nums">
                                  +{formatDurationMs(Math.max(0, c.timestamp - baseTs))}
                                </span>
                              </button>
                            ))}
                          </div>
                        )
                      )}

                      {detailTab === 'network' && (
                        networkEntries.length === 0 ? (
                          <div className="py-4 text-center text-xs text-subtle">
                            No network calls captured (enable &ldquo;Capture network&rdquo; in Project Settings).
                          </div>
                        ) : (
                          <div className="max-h-52 space-y-1 overflow-y-auto font-mono text-[11px]">
                            {networkEntries.map((n, idx) => {
                              const isErr = Boolean(n.error) || n.status >= 400 || n.status === 0;
                              return (
                                <button
                                  key={idx}
                                  type="button"
                                  onClick={() => jumpToTimestamp(n.timestamp)}
                                  className="flex w-full items-center justify-between gap-2 rounded bg-surface px-2 py-1 text-left hover:bg-surface-elevated"
                                >
                                  <span className="flex items-center gap-2 min-w-0">
                                    <Badge variant={isErr ? 'negative' : 'positive'} className="shrink-0 text-[9px]">
                                      {n.status || 'ERR'}
                                    </Badge>
                                    <span className="shrink-0 text-muted">{n.method}</span>
                                    <span className="truncate text-foreground">{n.url}</span>
                                    {n.error && <span className="truncate text-negative">{n.error}</span>}
                                  </span>
                                  <span className="shrink-0 text-[10px] text-subtle tabular-nums">
                                    {n.duration_ms}ms · +{formatDurationMs(Math.max(0, n.timestamp - baseTs))}
                                  </span>
                                </button>
                              );
                            })}
                          </div>
                        )
                      )}
                    </div>
                  </div>
                )}
              </div>
            ) : (
              <div className="flex h-72 items-center justify-center text-xs text-muted">
                Select a session to play back.
              </div>
            )}
          </Card>
        </div>
      )}
    </div>
  );
}
