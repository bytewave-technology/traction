import { useCallback, useEffect, useState } from 'react';
import { LineChart, Line, XAxis, YAxis, Tooltip, ResponsiveContainer, CartesianGrid, BarChart, Bar } from 'recharts';
import { Activity, Database, Download, GitMerge, LayoutDashboard, Play, Plus } from 'lucide-react';
import { apiV2, type SQLResult } from '@/lib/api_v2';
import { useApp } from '@/context/AppContext';
import { Button } from '@/components/ui/button';
import { Input } from '@/components/ui/input';
import { Badge, Card } from '@/components/ui/badge';

const SQL_TEMPLATES = [
  { label: 'Top events (7d)', q: `SELECT event_name, COUNT(*) AS total, COUNT(DISTINCT distinct_id) AS users\nFROM events\nGROUP BY event_name\nORDER BY total DESC\nLIMIT 20` },
  { label: 'Flag exposures', q: `SELECT json_extract(properties_json, '$.$feature_flag') AS flag,\n       json_extract(properties_json, '$.$feature_flag_response') AS variant,\n       COUNT(DISTINCT distinct_id) AS users\nFROM events\nWHERE event_name = '$feature_flag_called'\nGROUP BY flag, variant` },
  { label: 'Top errors', q: `SELECT type, title, occurrences, status\nFROM error_issues\nORDER BY occurrences DESC\nLIMIT 20` },
];

const COLORS = ['#5E6AD2', '#10B981', '#F59E0B', '#EF4444', '#06B6D4'];

export function InsightsPage() {
  const { currentProject, range } = useApp();
  const [tab, setTab] = useState<'trends' | 'paths' | 'stickiness' | 'sql' | 'dashboards'>('trends');

  // Trends
  const [trendEvents, setTrendEvents] = useState('$pageview');
  const [trendAgg, setTrendAgg] = useState<'total' | 'unique_users'>('unique_users');
  const [trendData, setTrendData] = useState<Record<string, unknown>[]>([]);
  const [trendNames, setTrendNames] = useState<string[]>([]);

  // Paths & Stickiness
  const [paths, setPaths] = useState<{ step: number; source: string; target: string; count: number }[]>([]);
  const [sticky, setSticky] = useState<{ days: number; users: number; pct: number }[]>([]);

  // SQL
  const [sqlText, setSqlText] = useState(SQL_TEMPLATES[0].q);
  const [sqlRes, setSqlRes] = useState<SQLResult | null>(null);
  const [sqlErr, setSqlErr] = useState('');

  // Dashboards
  const [dashboards, setDashboards] = useState<{ id: string; name: string; description: string }[]>([]);
  const [dashName, setDashName] = useState('');

  const loadTrends = useCallback(async () => {
    if (!currentProject) return;
    const series = trendEvents.split(',').map((s) => s.trim()).filter(Boolean);
    const res = await apiV2.trends(currentProject.id, { range, interval: range === '24h' ? 'hour' : 'day', aggregation: trendAgg, series });
    const rows = (res.buckets || []).map((b) => {
      const obj: Record<string, unknown> = { bucket: b };
      for (const s of res.series || []) obj[s.name] = s.points[b] ?? 0;
      return obj;
    });
    setTrendNames((res.series || []).map((s) => s.name));
    setTrendData(rows);
  }, [currentProject, range, trendEvents, trendAgg]);

  useEffect(() => {
    if (!currentProject) return;
    if (tab === 'trends') loadTrends();
    if (tab === 'paths') apiV2.paths(currentProject.id, 'pages', range).then((r) => setPaths(r.links || []));
    if (tab === 'stickiness') apiV2.stickiness(currentProject.id, '', range).then((r) => setSticky(r.buckets || []));
    if (tab === 'dashboards') apiV2.listDashboards(currentProject.id).then((r) => setDashboards(r.dashboards || []));
  }, [currentProject, range, tab, loadTrends]);

  const runSQL = async () => {
    if (!currentProject) return;
    setSqlErr('');
    try {
      setSqlRes(await apiV2.runSQL(currentProject.id, sqlText));
    } catch (e) {
      setSqlErr(e instanceof Error ? e.message : 'Query failed');
      setSqlRes(null);
    }
  };

  const exportCSV = () => {
    if (!sqlRes) return;
    const csv = [
      sqlRes.columns.join(','),
      ...sqlRes.rows.map((r) => r.map((v) => JSON.stringify(v ?? '')).join(',')),
    ].join('\n');
    const blob = new Blob([csv], { type: 'text/csv' });
    const a = document.createElement('a');
    a.href = URL.createObjectURL(blob);
    a.download = 'traction-query.csv';
    a.click();
  };

  if (!currentProject) return null;

  return (
    <div className="space-y-5">
      <div>
        <h1 className="text-xl font-normal tracking-tight text-foreground">Insights &amp; SQL</h1>
        <p className="mt-0.5 text-xs text-muted">Trends, Paths, Stickiness, Saved Dashboards, and project-scoped read-only SQLite SQL.</p>
      </div>

      <div className="seg-group">
        {[
          { id: 'trends', label: 'Trends', icon: Activity },
          { id: 'paths', label: 'Paths', icon: GitMerge },
          { id: 'stickiness', label: 'Stickiness', icon: Activity },
          { id: 'dashboards', label: 'Dashboards', icon: LayoutDashboard },
          { id: 'sql', label: 'SQL Explorer', icon: Database },
        ].map((t) => (
          <button
            key={t.id}
            type="button"
            onClick={() => setTab(t.id as typeof tab)}
            className={`seg-pill ${tab === t.id ? 'seg-pill-active' : 'seg-pill-idle'}`}
          >
            <t.icon className="h-3.5 w-3.5" /> {t.label}
          </button>
        ))}
      </div>

      {tab === 'trends' && (
        <Card className="p-4 space-y-4">
          <div className="flex flex-wrap items-center gap-2">
            <Input value={trendEvents} onChange={(e) => setTrendEvents(e.target.value)} placeholder="$pageview, signup_completed" className="max-w-xs font-mono" />
            <select value={trendAgg} onChange={(e) => setTrendAgg(e.target.value as typeof trendAgg)} className="h-8 rounded border border-border bg-surface px-2 text-xs">
              <option value="unique_users">Unique users</option>
              <option value="total">Total count</option>
            </select>
            <Button size="sm" onClick={loadTrends}>Run</Button>
          </div>
          <div className="h-72">
            <ResponsiveContainer width="100%" height="100%">
              <LineChart data={trendData}>
                <CartesianGrid strokeDasharray="3 3" stroke="rgba(255,255,255,0.06)" />
                <XAxis dataKey="bucket" tick={{ fontSize: 10 }} />
                <YAxis tick={{ fontSize: 10 }} />
                <Tooltip />
                {trendNames.map((n, i) => (
                  <Line key={n} type="monotone" dataKey={n} stroke={COLORS[i % COLORS.length]} strokeWidth={2} dot={false} />
                ))}
              </LineChart>
            </ResponsiveContainer>
          </div>
        </Card>
      )}

      {tab === 'paths' && (
        <Card className="p-4 space-y-2">
          <h2 className="text-xs font-semibold text-foreground">Top Navigation Flows ({range})</h2>
          {paths.length === 0 ? <p className="text-xs text-muted">No navigation paths yet.</p> : (
            <div className="space-y-1.5">
              {paths.map((l, i) => (
                <div key={i} className="flex items-center justify-between rounded bg-background px-3 py-2 font-mono text-xs">
                  <div className="flex items-center gap-2">
                    <Badge>step {l.step}</Badge>
                    <span>{l.source}</span>
                    <span className="text-subtle">→</span>
                    <span className="text-primary">{l.target}</span>
                  </div>
                  <span className="font-semibold text-foreground">{l.count} sessions</span>
                </div>
              ))}
            </div>
          )}
        </Card>
      )}

      {tab === 'stickiness' && (
        <Card className="p-4 space-y-3">
          <h2 className="text-xs font-semibold text-foreground">Stickiness (Active days per user)</h2>
          <div className="h-64">
            <ResponsiveContainer width="100%" height="100%">
              <BarChart data={sticky}>
                <CartesianGrid strokeDasharray="3 3" stroke="rgba(255,255,255,0.06)" />
                <XAxis dataKey="days" tick={{ fontSize: 10 }} />
                <YAxis tick={{ fontSize: 10 }} />
                <Tooltip />
                <Bar dataKey="users" fill="#5E6AD2" radius={[4, 4, 0, 0]} />
              </BarChart>
            </ResponsiveContainer>
          </div>
        </Card>
      )}

      {tab === 'dashboards' && (
        <div className="space-y-3">
          <div className="flex gap-2 max-w-md">
            <Input value={dashName} onChange={(e) => setDashName(e.target.value)} placeholder="Executive Overview" />
            <Button size="sm" onClick={async () => {
              if (!dashName.trim()) return;
              await apiV2.createDashboard(currentProject.id, dashName.trim());
              setDashName('');
              apiV2.listDashboards(currentProject.id).then((r) => setDashboards(r.dashboards || []));
            }}><Plus className="h-3.5 w-3.5" /> Create</Button>
          </div>
          <div className="grid gap-3 sm:grid-cols-2 lg:grid-cols-3">
            {dashboards.map((d) => (
              <Card key={d.id} className="p-4">
                <div className="text-sm font-medium text-foreground">{d.name}</div>
                <p className="text-xs text-muted mt-1">{d.description || 'Custom saved dashboard'}</p>
              </Card>
            ))}
          </div>
        </div>
      )}

      {tab === 'sql' && (
        <div className="space-y-3">
          <div className="flex flex-wrap gap-1.5">
            {SQL_TEMPLATES.map((t) => (
              <Button key={t.label} variant="secondary" size="sm" onClick={() => setSqlText(t.q)}>
                {t.label}
              </Button>
            ))}
          </div>
          <Card className="p-3 space-y-2">
            <textarea
              value={sqlText}
              onChange={(e) => setSqlText(e.target.value)}
              rows={6}
              className="w-full rounded border border-border bg-background p-3 font-mono text-xs text-foreground"
            />
            <div className="flex items-center justify-between">
              <span className="font-mono text-[10px] text-subtle">
                Read-only SQLite · Scoped tables: events, persons, groups, replays, error_issues, error_events
              </span>
              <div className="flex gap-2">
                {sqlRes && (
                  <Button variant="secondary" size="sm" onClick={exportCSV}>
                    <Download className="h-3.5 w-3.5" /> CSV
                  </Button>
                )}
                <Button size="sm" onClick={runSQL}>
                  <Play className="h-3.5 w-3.5" /> Run Query
                </Button>
              </div>
            </div>
            {sqlErr && <p className="text-xs text-negative font-mono">{sqlErr}</p>}
          </Card>

          {sqlRes && (
            <Card className="overflow-x-auto p-3">
              <div className="mb-2 text-[10px] font-mono text-subtle">
                {sqlRes.row_count} rows · {sqlRes.duration_ms}ms {sqlRes.truncated ? '(truncated)' : ''}
              </div>
              <table className="w-full text-left font-mono text-[11px]">
                <thead className="border-b border-border text-subtle">
                  <tr>{sqlRes.columns.map((c) => <th key={c} className="px-2 py-1">{c}</th>)}</tr>
                </thead>
                <tbody>
                  {sqlRes.rows.map((row, ri) => (
                    <tr key={ri} className="border-b border-border/50">
                      {row.map((cell, ci) => <td key={ci} className="px-2 py-1 text-foreground">{String(cell ?? 'null')}</td>)}
                    </tr>
                  ))}
                </tbody>
              </table>
            </Card>
          )}
        </div>
      )}
    </div>
  );
}
