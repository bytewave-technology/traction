import { useCallback, useEffect, useState } from 'react';
import { AlertTriangle, Clock, PlaySquare, RefreshCw, User } from 'lucide-react';
import { api, type ReplayItem } from '@/lib/api';
import { apiV2 } from '@/lib/api_v2';
import { useApp } from '@/context/AppContext';
import { formatDurationMs, formatRelativeTime } from '@/lib/utils';
import { Button } from '@/components/ui/button';
import { Badge, Card } from '@/components/ui/badge';
import { ReplayPlayer } from '@/components/ReplayPlayer';

export function ReplaysPage() {
  const { currentProject, range } = useApp();
  const [replays, setReplays] = useState<ReplayItem[]>([]);
  const [loading, setLoading] = useState(true);
  const [selected, setSelected] = useState<ReplayItem | null>(null);
  const [replayEvents, setReplayEvents] = useState<unknown[]>([]);
  const [timeline, setTimeline] = useState<{ id: string; event_name: string; pathname: string; properties_json: string; timestamp: string }[]>([]);
  const [loadingPlayer, setLoadingPlayer] = useState(false);

  const loadList = useCallback(async () => {
    if (!currentProject) return;
    setLoading(true);
    try {
      const res = await api.listReplays(currentProject.id, range);
      const list = res.replays || [];
      setReplays(list);
      if (list.length > 0 && !selected) {
        selectReplay(list[0]);
      } else if (list.length === 0) {
        setSelected(null);
        setReplayEvents([]);
      }
    } finally {
      setLoading(false);
    }
  }, [currentProject, range]);

  const selectReplay = async (item: ReplayItem) => {
    if (!currentProject) return;
    setSelected(item);
    setLoadingPlayer(true);
    try {
      const [res, tl] = await Promise.all([
        api.getReplay(currentProject.id, item.id),
        apiV2.replayTimeline(currentProject.id, item.id).catch(() => ({ timeline: [] })),
      ]);
      setReplayEvents(res.events || []);
      setTimeline(tl.timeline || []);
    } finally {
      setLoadingPlayer(false);
    }
  };

  useEffect(() => {
    setSelected(null);
    setReplayEvents([]);
    loadList();
  }, [currentProject, range]);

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

      {replays.length === 0 ? (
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
          <Card className="lg:col-span-4 overflow-hidden">
            <div className="border-b border-border bg-surface-elevated px-3.5 py-2.5 text-[11px] font-medium text-muted">
              Sessions ({replays.length})
            </div>
            <div className="max-h-[560px] divide-y divide-border overflow-y-auto">
              {replays.map((rep) => (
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
              ))}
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
                    <ReplayPlayer events={replayEvents} />
                    {timeline.length > 0 && (
                      <div className="rounded-md border border-border bg-background p-3">
                        <div className="mb-2 text-[10px] font-medium uppercase tracking-wider text-subtle">
                          Session Timeline & Active Flags ({timeline.length})
                        </div>
                        <div className="max-h-48 space-y-1 overflow-y-auto font-mono text-[11px]">
                          {timeline.map((ev) => (
                            <div key={ev.id} className="flex items-center justify-between gap-2 rounded bg-surface px-2 py-1">
                              <span className="truncate">
                                <span className={ev.event_name === '$feature_flag_called' ? 'text-primary' : 'text-foreground'}>
                                  {ev.event_name}
                                </span>{' '}
                                <span className="text-muted">{ev.pathname}</span>
                              </span>
                              <span className="shrink-0 text-[10px] text-subtle">
                                {new Date(ev.timestamp).toLocaleTimeString()}
                              </span>
                            </div>
                          ))}
                        </div>
                      </div>
                    )}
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
