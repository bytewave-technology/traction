import { useCallback, useEffect, useState } from 'react';
import { Bug, CheckCircle2, EyeOff, RotateCcw } from 'lucide-react';
import { apiV2, type ErrorEvent, type ErrorIssue } from '@/lib/api_v2';
import { useApp } from '@/context/AppContext';
import { Button } from '@/components/ui/button';
import { Badge, Card } from '@/components/ui/badge';
import { Dialog, DialogContent, DialogHeader, DialogTitle } from '@/components/ui/dialog';

export function ErrorsPage() {
  const { currentProject } = useApp();
  const [status, setStatus] = useState<'open' | 'resolved' | 'ignored' | 'all'>('open');
  const [issues, setIssues] = useState<ErrorIssue[]>([]);
  const [selected, setSelected] = useState<{ issue: ErrorIssue; events: ErrorEvent[] } | null>(null);

  const load = useCallback(async () => {
    if (!currentProject) return;
    const res = await apiV2.listErrors(currentProject.id, status);
    setIssues(res.issues || []);
  }, [currentProject, status]);

  useEffect(() => {
    load();
  }, [load]);

  const setIssueStatus = async (issueId: string, next: 'open' | 'resolved' | 'ignored') => {
    if (!currentProject) return;
    await apiV2.updateErrorStatus(currentProject.id, issueId, next);
    setSelected(null);
    load();
  };

  if (!currentProject) return null;

  return (
    <div className="space-y-5">
      <div className="flex flex-wrap items-end justify-between gap-3">
        <div>
          <h1 className="text-xl font-normal tracking-tight text-foreground">Errors</h1>
          <p className="mt-0.5 text-xs text-muted">
            Grouped exceptions correlated directly with active Feature Flags &amp; Session Replays.
          </p>
        </div>
        <div className="seg-group">
          {(['open', 'resolved', 'ignored', 'all'] as const).map((st) => (
            <button
              key={st}
              type="button"
              onClick={() => setStatus(st)}
              className={`seg-pill capitalize ${status === st ? 'seg-pill-active' : 'seg-pill-idle'}`}
            >
              {st}
            </button>
          ))}
        </div>
      </div>

      <Card className="divide-y divide-border">
        {issues.length === 0 ? (
          <div className="p-10 text-center">
            <Bug className="mx-auto h-7 w-7 text-subtle" />
            <p className="mt-2 text-xs text-muted">No {status} error issues recorded.</p>
          </div>
        ) : (
          issues.map((iss) => (
            <button
              key={iss.id}
              type="button"
              onClick={async () => setSelected(await apiV2.getError(currentProject.id, iss.id))}
              className="flex w-full items-center justify-between px-4 py-3 text-left text-xs hover:bg-surface-elevated"
            >
              <div className="min-w-0 pr-4">
                <div className="flex items-center gap-2">
                  <Badge variant={iss.status === 'open' ? 'negative' : iss.status === 'resolved' ? 'positive' : 'default'}>
                    {iss.type}
                  </Badge>
                  <span className="truncate font-medium text-foreground">{iss.title}</span>
                </div>
                <p className="mt-1 font-mono text-[10px] text-subtle">
                  {iss.culprit || 'unknown'} · release {iss.release || '—'} · last seen {new Date(iss.last_seen_at).toLocaleString()}
                </p>
              </div>
              <div className="shrink-0 text-right font-mono text-[11px]">
                <div className="text-foreground">{iss.occurrences} events</div>
                <div className="text-subtle">{iss.affected_users} users</div>
              </div>
            </button>
          ))
        )}
      </Card>

      <Dialog open={Boolean(selected)} onOpenChange={(o) => !o && setSelected(null)}>
        <DialogContent className="max-w-2xl max-h-[85vh] overflow-y-auto">
          {selected && (
            <>
              <DialogHeader>
                <DialogTitle className="text-sm">{selected.issue.type}: {selected.issue.title}</DialogTitle>
              </DialogHeader>
              <div className="space-y-4 text-xs">
                <div className="flex flex-wrap gap-2">
                  <Button size="sm" variant="secondary" onClick={() => setIssueStatus(selected.issue.id, 'resolved')}>
                    <CheckCircle2 className="h-3.5 w-3.5 text-positive" /> Resolve
                  </Button>
                  <Button size="sm" variant="outline" onClick={() => setIssueStatus(selected.issue.id, 'ignored')}>
                    <EyeOff className="h-3.5 w-3.5" /> Ignore
                  </Button>
                  <Button size="sm" variant="outline" onClick={() => setIssueStatus(selected.issue.id, 'open')}>
                    <RotateCcw className="h-3.5 w-3.5" /> Reopen
                  </Button>
                </div>

                {selected.issue.flag_correlation && Object.keys(selected.issue.flag_correlation).length > 0 && (
                  <Card className="p-3 space-y-1.5">
                    <div className="text-[10px] uppercase text-subtle">Active Feature Flag Correlation</div>
                    {Object.entries(selected.issue.flag_correlation).map(([fk, variants]) => (
                      <div key={fk} className="flex flex-wrap items-center gap-2 font-mono text-[11px]">
                        <span className="text-foreground">{fk}:</span>
                        {Object.entries(variants).map(([v, cnt]) => (
                          <Badge key={v} variant="primary">{v} ({cnt}x)</Badge>
                        ))}
                      </div>
                    ))}
                  </Card>
                )}

                {selected.events.slice(0, 5).map((ev) => (
                  <div key={ev.id} className="rounded border border-border bg-background p-3 space-y-1.5">
                    <div className="flex justify-between font-mono text-[10px] text-subtle">
                      <span>{ev.browser} / {ev.os} · {ev.distinct_id || 'anon'}</span>
                      <span>{new Date(ev.timestamp).toLocaleString()}</span>
                    </div>
                    {ev.stack_trace && <pre className="overflow-x-auto font-mono text-[10px] text-muted">{ev.stack_trace}</pre>}
                  </div>
                ))}
              </div>
            </>
          )}
        </DialogContent>
      </Dialog>
    </div>
  );
}
