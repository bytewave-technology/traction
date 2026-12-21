import { useEffect, useState } from 'react';
import { XAxis, YAxis, Tooltip, ResponsiveContainer, CartesianGrid, BarChart, Bar } from 'recharts';
import { Activity, Database, Download, GitMerge, LayoutDashboard, Play } from 'lucide-react';
import { api, type SQLResult } from '@/lib/api';
import { useApp } from '@/context/AppContext';
import { Button } from '@/components/ui/button';
import { Badge, Card } from '@/components/ui/badge';
import { Input } from '@/components/ui/input';
import { TrendBuilder } from '@/components/insights/TrendBuilder';
import { DashboardsView } from '@/components/insights/DashboardsView';
import { SaveInsight } from '@/components/insights/SaveInsight';
import { SQLTableView } from '@/components/insights/InsightView';

const SQL_TEMPLATES = [
  { label: 'Top events (7d)', q: `SELECT event_name, COUNT(*) AS total, COUNT(DISTINCT distinct_id) AS users\nFROM events\nGROUP BY event_name\nORDER BY total DESC\nLIMIT 20` },
  { label: 'Flag exposures', q: `SELECT json_extract(properties_json, '$.$feature_flag') AS flag,\n       json_extract(properties_json, '$.$feature_flag_response') AS variant,\n       COUNT(DISTINCT distinct_id) AS users\nFROM events\nWHERE event_name = '$feature_flag_called'\nGROUP BY flag, variant` },
  { label: 'Top errors', q: `SELECT type, title, occurrences, status\nFROM error_issues\nORDER BY occurrences DESC\nLIMIT 20` },
];

export function InsightsPage() {
  const { currentProject, range } = useApp();
  const [tab, setTab] = useState<'trends' | 'paths' | 'stickiness' | 'sql' | 'dashboards'>('trends');

  // Paths & Stickiness
  const [paths, setPaths] = useState<{ step: number; source: string; target: string; count: number }[]>([]);
  const [pathMode, setPathMode] = useState<'pages' | 'events'>('pages');
  const [maxSteps, setMaxSteps] = useState(4);
  const [sticky, setSticky] = useState<{ days: number; users: number; pct: number }[]>([]);
  const [stickyEvent, setStickyEvent] = useState('');
  const [eventNames, setEventNames] = useState<string[]>([]);

  // SQL
  const [sqlText, setSqlText] = useState(SQL_TEMPLATES[0].q);
  const [sqlRes, setSqlRes] = useState<SQLResult | null>(null);
  const [sqlErr, setSqlErr] = useState('');

  useEffect(() => {
    if (!currentProject) return;
    api.listEventNames(currentProject.id, '90d').then((r) => setEventNames(r.event_names || [])).catch(() => {});
  }, [currentProject]);

  useEffect(() => {
    if (!currentProject) return;
    if (tab === 'paths') api.paths(currentProject.id, pathMode, range, maxSteps).then((r) => setPaths(r.links || []));
    if (tab === 'stickiness') api.stickiness(currentProject.id, stickyEvent.trim(), range).then((r) => setSticky(r.buckets || []));
  }, [currentProject, range, tab, pathMode, maxSteps, stickyEvent]);

  const runSQL = async () => {
    if (!currentProject) return;
    setSqlErr('');
    try {
      setSqlRes(await api.runSQL(currentProject.id, sqlText));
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

      {tab === 'trends' && <TrendBuilder projectId={currentProject.id} range={range} />}

      {tab === 'paths' && (
        <Card className="p-4 space-y-3">
          <div className="flex flex-wrap items-center justify-between gap-2">
            <h2 className="text-xs font-semibold text-foreground">Top Navigation Flows ({range})</h2>
            <div className="flex flex-wrap items-center gap-2">
              <div className="seg-group">
                {(['pages', 'events'] as const).map((m) => (
                  <button
                    key={m}
                    type="button"
                    onClick={() => setPathMode(m)}
                    className={`seg-pill capitalize ${pathMode === m ? 'seg-pill-active' : 'seg-pill-idle'}`}
                  >
                    {m}
                  </button>
                ))}
              </div>
              <label className="flex items-center gap-1.5 text-xs text-muted">
                Steps
                <select
                  value={maxSteps}
                  onChange={(e) => setMaxSteps(Number(e.target.value))}
                  className="h-8 rounded border border-border bg-surface px-2 text-xs"
                >
                  {[2, 3, 4, 5, 6].map((n) => (
                    <option key={n} value={n}>
                      {n}
                    </option>
                  ))}
                </select>
              </label>
              <SaveInsight
                projectId={currentProject.id}
                kind="paths"
                config={{ mode: pathMode, range, max_steps: maxSteps }}
                defaultName={`Paths (${pathMode}, ${maxSteps} steps)`}
              />
            </div>
          </div>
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
          <datalist id="stickiness-events">
            {eventNames.map((n) => (
              <option key={n} value={n} />
            ))}
          </datalist>
          <div className="flex flex-wrap items-center justify-between gap-2">
            <h2 className="text-xs font-semibold text-foreground">Stickiness (Active days per user)</h2>
            <div className="flex flex-wrap items-center gap-2">
              <Input
                list="stickiness-events"
                value={stickyEvent}
                onChange={(e) => setStickyEvent(e.target.value)}
                placeholder="All events (filter optional)"
                className="h-8 w-52 font-mono text-xs"
              />
              <SaveInsight
                projectId={currentProject.id}
                kind="stickiness"
                config={{ range, event_name: stickyEvent.trim() }}
                defaultName={`Stickiness${stickyEvent.trim() ? ` (${stickyEvent.trim()})` : ''}`}
              />
            </div>
          </div>
          <div className="h-64">
            <ResponsiveContainer width="100%" height="100%">
              <BarChart data={sticky}>
                <CartesianGrid strokeDasharray="3 3" stroke="rgba(255,255,255,0.06)" />
                <XAxis dataKey="days" tick={{ fontSize: 10 }} />
                <YAxis tick={{ fontSize: 10 }} />
                <Tooltip />
                <Bar dataKey="users" fill="var(--series-1)" radius={[4, 4, 0, 0]} />
              </BarChart>
            </ResponsiveContainer>
          </div>
        </Card>
      )}

      {tab === 'dashboards' && <DashboardsView projectId={currentProject.id} />}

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
                Read-only SQLite · Tables: events, persons, person_distinct_ids, groups, group_type_mapping, replays, error_issues, error_events
              </span>
              <div className="flex gap-2">
                {sqlRes && (
                  <Button variant="secondary" size="sm" onClick={exportCSV}>
                    <Download className="h-3.5 w-3.5" /> CSV
                  </Button>
                )}
                <SaveInsight projectId={currentProject.id} kind="sql" config={{ query: sqlText }} defaultName="SQL query" />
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
              <SQLTableView result={sqlRes} />
            </Card>
          )}
        </div>
      )}
    </div>
  );
}
