import { useCallback, useEffect, useState } from 'react';
import { ArrowLeft, Maximize2, Minimize2, Plus, RefreshCw, Trash2 } from 'lucide-react';
import { api, type ChartDisplay, type Dashboard, type Insight } from '@/lib/api';
import { Button } from '@/components/ui/button';
import { Input } from '@/components/ui/input';
import { Badge, Card } from '@/components/ui/badge';
import { InsightView } from './InsightView';

const RANGES = [
  { id: '', label: 'Saved range' },
  { id: '7d', label: 'Last 7 days' },
  { id: '30d', label: 'Last 30 days' },
  { id: '90d', label: 'Last 90 days' },
  { id: 'mtd', label: 'This month' },
  { id: '12m', label: 'Last 12 months' },
];

export function DashboardsView({ projectId }: { projectId: string }) {
  const [dashboards, setDashboards] = useState<Dashboard[]>([]);
  const [openId, setOpenId] = useState('');
  const [name, setName] = useState('');

  const load = useCallback(() => {
    api.listDashboards(projectId).then((r) => setDashboards(r.dashboards || []));
  }, [projectId]);

  useEffect(load, [load]);

  if (openId) {
    return (
      <DashboardDetail
        projectId={projectId}
        dashboardId={openId}
        onBack={() => {
          setOpenId('');
          load();
        }}
      />
    );
  }

  return (
    <div className="space-y-3">
      <form
        className="flex max-w-md gap-2"
        onSubmit={async (e) => {
          e.preventDefault();
          if (!name.trim()) return;
          const { dashboard } = await api.createDashboard(projectId, name.trim());
          setName('');
          setOpenId(dashboard.id);
        }}
      >
        <Input value={name} onChange={(e) => setName(e.target.value)} placeholder="New dashboard name" />
        <Button size="sm" type="submit">
          <Plus className="h-3.5 w-3.5" /> Create
        </Button>
      </form>
      {dashboards.length === 0 ? (
        <p className="text-xs text-muted">No dashboards yet. Build a trend, funnel or query and save it to a dashboard.</p>
      ) : (
        <div className="grid gap-3 sm:grid-cols-2 lg:grid-cols-3">
          {dashboards.map((d) => (
            <button key={d.id} type="button" onClick={() => setOpenId(d.id)} className="text-left">
              <Card className="p-4 transition-colors hover:border-border-strong">
                <div className="text-sm font-medium text-foreground">{d.name}</div>
                <p className="mt-1 text-xs text-muted">{d.description || 'Open dashboard'}</p>
              </Card>
            </button>
          ))}
        </div>
      )}
    </div>
  );
}

function DashboardDetail({ projectId, dashboardId, onBack }: { projectId: string; dashboardId: string; onBack: () => void }) {
  const [dashboard, setDashboard] = useState<Dashboard | null>(null);
  const [range, setRange] = useState('');
  const [refresh, setRefresh] = useState(0);

  const load = useCallback(() => {
    api.getDashboard(projectId, dashboardId).then((r) => setDashboard(r.dashboard));
  }, [projectId, dashboardId]);

  useEffect(load, [load]);

  if (!dashboard) return null;
  const insights = dashboard.insights ?? [];

  return (
    <div className="space-y-3">
      <div className="flex flex-wrap items-center gap-2">
        <Button variant="ghost" size="sm" onClick={onBack}>
          <ArrowLeft className="h-3.5 w-3.5" />
        </Button>
        <h2 className="text-sm font-medium text-foreground">{dashboard.name}</h2>
        <div className="ml-auto flex items-center gap-2">
          <select value={range} onChange={(e) => setRange(e.target.value)} className="h-8 rounded border border-border bg-surface px-2 text-xs">
            {RANGES.map((r) => (
              <option key={r.id} value={r.id}>
                {r.label}
              </option>
            ))}
          </select>
          <Button variant="secondary" size="sm" onClick={() => setRefresh((n) => n + 1)}>
            <RefreshCw className="h-3.5 w-3.5" /> Refresh
          </Button>
          <Button
            variant="ghost"
            size="sm"
            onClick={async () => {
              if (!window.confirm(`Delete the dashboard "${dashboard.name}" and its ${insights.length} insights?`)) return;
              await Promise.all(insights.map((i) => api.deleteInsight(projectId, i.id)));
              await api.deleteDashboard(projectId, dashboard.id);
              onBack();
            }}
          >
            <Trash2 className="h-3.5 w-3.5" />
          </Button>
        </div>
      </div>

      {insights.length === 0 ? (
        <p className="text-xs text-muted">This dashboard is empty. Save a trend, funnel or SQL query to it from its tab.</p>
      ) : (
        <div className="grid gap-3 lg:grid-cols-2">
          {insights.map((ins) => (
            <InsightTile key={ins.id} projectId={projectId} insight={ins} range={range} refresh={refresh} onChange={load} />
          ))}
        </div>
      )}
    </div>
  );
}

function InsightTile({
  projectId,
  insight,
  range,
  refresh,
  onChange,
}: {
  projectId: string;
  insight: Insight;
  range: string;
  refresh: number;
  onChange: () => void;
}) {
  const [result, setResult] = useState<unknown>(null);
  const [error, setError] = useState('');

  useEffect(() => {
    let live = true;
    setError('');
    api
      .insightResult(projectId, insight.id, range)
      .then((r) => live && setResult(r.result))
      .catch((e) => live && setError(e instanceof Error ? e.message : 'Query failed'));
    return () => {
      live = false;
    };
  }, [projectId, insight.id, range, refresh]);

  const wide = insight.col_span === 2;
  return (
    <Card className={`space-y-3 p-4 ${wide ? 'lg:col-span-2' : ''}`}>
      <div className="flex items-center gap-2">
        <span className="truncate text-xs font-medium text-foreground">{insight.name}</span>
        <Badge>{insight.kind}</Badge>
        <div className="ml-auto flex items-center gap-1">
          <button
            type="button"
            aria-label={wide ? 'Make narrow' : 'Make wide'}
            className="rounded p-1 text-muted hover:text-foreground"
            onClick={async () => {
              await api.updateInsight(projectId, insight.id, { col_span: wide ? 1 : 2 });
              onChange();
            }}
          >
            {wide ? <Minimize2 className="h-3.5 w-3.5" /> : <Maximize2 className="h-3.5 w-3.5" />}
          </button>
          <button
            type="button"
            aria-label="Delete insight"
            className="rounded p-1 text-muted hover:text-foreground"
            onClick={async () => {
              if (!window.confirm(`Delete "${insight.name}"?`)) return;
              await api.deleteInsight(projectId, insight.id);
              onChange();
            }}
          >
            <Trash2 className="h-3.5 w-3.5" />
          </button>
        </div>
      </div>
      {error ? (
        <p className="font-mono text-xs text-negative">{error}</p>
      ) : result === null ? (
        <div className="h-40 animate-pulse rounded bg-surface-elevated" />
      ) : (
        <InsightView kind={insight.kind} result={result} display={insight.query_config.display as ChartDisplay | undefined} height={220} />
      )}
    </Card>
  );
}
