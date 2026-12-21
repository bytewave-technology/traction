import { useCallback, useEffect, useState, type ChangeEvent, type FormEvent } from 'react';
import { Link } from 'react-router-dom';
import { Bug, CheckCircle2, EyeOff, FileCode2, PlaySquare, RotateCcw, Search, Upload } from 'lucide-react';
import { api, type ErrorEvent, type ErrorIssue, type SourceMapRecord } from '@/lib/api';
import { useApp } from '@/context/AppContext';
import { Button } from '@/components/ui/button';
import { Input } from '@/components/ui/input';
import { Badge, Card } from '@/components/ui/badge';
import { Dialog, DialogContent, DialogHeader, DialogTitle } from '@/components/ui/dialog';

export function ErrorsPage() {
  const { currentProject } = useApp();
  const [tab, setTab] = useState<'issues' | 'sourcemaps'>('issues');
  const [status, setStatus] = useState<'open' | 'resolved' | 'ignored' | 'all'>('open');
  const [search, setSearch] = useState('');
  const [issues, setIssues] = useState<ErrorIssue[]>([]);
  const [selected, setSelected] = useState<{ issue: ErrorIssue; events: ErrorEvent[] } | null>(null);

  // Source maps state
  const [maps, setMaps] = useState<SourceMapRecord[]>([]);
  const [mapReleaseFilter, setMapReleaseFilter] = useState('');
  const [uploadRelease, setUploadRelease] = useState('');
  const [uploadFilename, setUploadFilename] = useState('');
  const [uploadContent, setUploadContent] = useState('');
  const [uploadStatus, setUploadStatus] = useState('');
  const [uploading, setUploading] = useState(false);

  const loadIssues = useCallback(async () => {
    if (!currentProject) return;
    const res = await api.listErrors(currentProject.id, status, search);
    setIssues(res.issues || []);
  }, [currentProject, status, search]);

  const loadMaps = useCallback(async () => {
    if (!currentProject) return;
    const res = await api.listSourceMaps(currentProject.id, mapReleaseFilter);
    setMaps(res.source_maps || []);
  }, [currentProject, mapReleaseFilter]);

  useEffect(() => {
    if (tab === 'issues') loadIssues();
    else loadMaps();
  }, [tab, loadIssues, loadMaps]);

  const setIssueStatus = async (issueId: string, next: 'open' | 'resolved' | 'ignored') => {
    if (!currentProject) return;
    await api.updateErrorStatus(currentProject.id, issueId, next);
    setSelected(null);
    loadIssues();
  };

  const handleFilePick = async (e: ChangeEvent<HTMLInputElement>) => {
    const file = e.target.files?.[0];
    if (!file) return;
    if (!uploadFilename.trim()) setUploadFilename(file.name);
    const text = await file.text();
    setUploadContent(text);
  };

  const handleUploadMap = async (e: FormEvent) => {
    e.preventDefault();
    if (!currentProject || !uploadRelease.trim() || !uploadFilename.trim() || !uploadContent.trim()) {
      setUploadStatus('Release, filename, and source map JSON content are required.');
      return;
    }
    setUploading(true);
    setUploadStatus('');
    try {
      await api.uploadSourceMap(currentProject.id, {
        release: uploadRelease.trim(),
        filename: uploadFilename.trim(),
        content: uploadContent,
      });
      setUploadFilename('');
      setUploadContent('');
      setUploadStatus('Source map uploaded.');
      loadMaps();
    } catch (err) {
      setUploadStatus(err instanceof Error ? err.message : 'Upload failed');
    } finally {
      setUploading(false);
    }
  };

  if (!currentProject) return null;

  return (
    <div className="space-y-5">
      <div className="flex flex-wrap items-end justify-between gap-3">
        <div>
          <h1 className="text-xl font-normal tracking-tight text-foreground">Errors</h1>
          <p className="mt-0.5 text-xs text-muted">
            Grouped exceptions correlated with active Feature Flags, Session Replays, and Source Maps.
          </p>
        </div>
        <div className="seg-group">
          <button
            type="button"
            onClick={() => setTab('issues')}
            className={`seg-pill ${tab === 'issues' ? 'seg-pill-active' : 'seg-pill-idle'}`}
          >
            <Bug className="h-3.5 w-3.5" /> Issues ({issues.length})
          </button>
          <button
            type="button"
            onClick={() => setTab('sourcemaps')}
            className={`seg-pill ${tab === 'sourcemaps' ? 'seg-pill-active' : 'seg-pill-idle'}`}
          >
            <FileCode2 className="h-3.5 w-3.5" /> Source Maps ({maps.length})
          </button>
        </div>
      </div>

      {tab === 'issues' && (
        <div className="space-y-3">
          <div className="flex flex-wrap items-center justify-between gap-3">
            <div className="relative w-full sm:w-72">
              <Search className="pointer-events-none absolute left-2.5 top-2 h-3.5 w-3.5 text-subtle" />
              <Input
                value={search}
                onChange={(e) => setSearch(e.target.value)}
                placeholder="Search title, type, or culprit…"
                className="h-8 pl-8 text-xs"
              />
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
                  onClick={async () => setSelected(await api.getError(currentProject.id, iss.id))}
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
        </div>
      )}

      {tab === 'sourcemaps' && (
        <div className="grid gap-4 lg:grid-cols-2">
          <Card className="p-4 space-y-3">
            <h2 className="text-xs font-semibold text-foreground">Upload Source Map (v3)</h2>
            <form onSubmit={handleUploadMap} className="space-y-2.5">
              <div className="grid gap-2 sm:grid-cols-2">
                <Input
                  value={uploadRelease}
                  onChange={(e) => setUploadRelease(e.target.value)}
                  placeholder="Release (e.g. 1.4.0)"
                  className="h-8 font-mono text-xs"
                />
                <Input
                  value={uploadFilename}
                  onChange={(e) => setUploadFilename(e.target.value)}
                  placeholder="app.min.js.map"
                  className="h-8 font-mono text-xs"
                />
              </div>
              <label className="block text-[11px] text-muted">
                Choose `.map` file
                <input
                  type="file"
                  accept=".map,.json,application/json"
                  onChange={handleFilePick}
                  className="mt-1 block w-full text-xs text-muted file:mr-3 file:rounded file:border file:border-border file:bg-surface-elevated file:px-2.5 file:py-1 file:text-xs file:text-foreground"
                />
              </label>
              <textarea
                value={uploadContent}
                onChange={(e) => setUploadContent(e.target.value)}
                rows={6}
                placeholder='{"version":3,"sources":["src/app.ts"],"names":[],"mappings":"..."}'
                className="w-full rounded border border-border bg-background p-2.5 font-mono text-[11px] text-foreground"
              />
              <div className="flex items-center gap-3">
                <Button type="submit" size="sm" disabled={uploading}>
                  <Upload className="h-3.5 w-3.5" /> {uploading ? 'Uploading…' : 'Upload Source Map'}
                </Button>
                {uploadStatus && <span className="text-xs text-muted">{uploadStatus}</span>}
              </div>
            </form>
          </Card>

          <Card className="p-4 space-y-3">
            <div className="flex items-center justify-between gap-2">
              <h2 className="text-xs font-semibold text-foreground">Uploaded Maps</h2>
              <Input
                value={mapReleaseFilter}
                onChange={(e) => setMapReleaseFilter(e.target.value)}
                placeholder="Filter by release…"
                className="h-7 w-40 font-mono text-xs"
              />
            </div>
            {maps.length === 0 ? (
              <p className="py-8 text-center text-xs text-subtle">No source maps uploaded yet.</p>
            ) : (
              <div className="space-y-1.5">
                {maps.map((m) => (
                  <div key={m.id} className="flex items-center justify-between rounded border border-border bg-background px-3 py-2 text-xs">
                    <div className="min-w-0 pr-2">
                      <div className="truncate font-mono text-foreground">{m.filename}</div>
                      <div className="font-mono text-[10px] text-subtle">
                        release {m.release} · {(m.size_bytes / 1024).toFixed(1)} KB
                      </div>
                    </div>
                    <span className="shrink-0 font-mono text-[10px] text-subtle">
                      {new Date(m.created_at).toLocaleDateString()}
                    </span>
                  </div>
                ))}
              </div>
            )}
          </Card>
        </div>
      )}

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
                  <div key={ev.id} className="rounded border border-border bg-background p-3 space-y-2">
                    <div className="flex flex-wrap items-center justify-between gap-2 font-mono text-[10px] text-subtle">
                      <span>{ev.browser} / {ev.os} · {ev.distinct_id || 'anon'} · release {ev.release || '—'}</span>
                      <div className="flex items-center gap-2">
                        {ev.replay_id && (
                          <Link
                            to={`/app/replays?replay_id=${encodeURIComponent(ev.replay_id)}`}
                            className="inline-flex items-center gap-1 rounded border border-primary/40 bg-primary/10 px-2 py-0.5 text-[10px] font-medium text-primary hover:bg-primary/20"
                          >
                            <PlaySquare className="h-3 w-3" /> Watch Replay
                          </Link>
                        )}
                        <span>{new Date(ev.timestamp).toLocaleString()}</span>
                      </div>
                    </div>

                    {ev.frames && ev.frames.length > 0 && (
                      <div className="space-y-1 rounded border border-border/70 bg-surface p-2 font-mono text-[10px]">
                        <div className="text-[9px] uppercase tracking-wide text-subtle">Stack Frames</div>
                        {ev.frames.map((fr, idx) => (
                          <div key={idx} className="flex items-center justify-between gap-2">
                            <span className="truncate text-foreground">{fr.function || '<anonymous>'}</span>
                            <span className="shrink-0 text-primary">
                              {fr.filename}:{fr.line}{fr.col ? `:${fr.col}` : ''}
                            </span>
                          </div>
                        ))}
                      </div>
                    )}

                    {ev.stack_trace && (
                      <pre className="overflow-x-auto font-mono text-[10px] text-muted">{ev.stack_trace}</pre>
                    )}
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
