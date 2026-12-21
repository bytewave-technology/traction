import { useEffect, useState } from 'react';
import { Check, LayoutDashboard } from 'lucide-react';
import { api, type Dashboard, type InsightKind } from '@/lib/api';
import { Button } from '@/components/ui/button';
import { Input } from '@/components/ui/input';

/** Saves the query on screen as an insight, on a dashboard or a new one. */
export function SaveInsight({
  projectId,
  kind,
  config,
  defaultName,
}: {
  projectId: string;
  kind: InsightKind;
  config: Record<string, unknown>;
  defaultName: string;
}) {
  const [open, setOpen] = useState(false);
  const [name, setName] = useState(defaultName);
  const [dashboards, setDashboards] = useState<Dashboard[]>([]);
  const [dashboardId, setDashboardId] = useState('');
  const [newDashboard, setNewDashboard] = useState('');
  const [saved, setSaved] = useState(false);
  const [error, setError] = useState('');

  useEffect(() => {
    if (!open) return;
    setName(defaultName);
    setSaved(false);
    api.listDashboards(projectId).then((r) => {
      setDashboards(r.dashboards || []);
      if (!dashboardId && r.dashboards?.length) setDashboardId(r.dashboards[0].id);
    });
  }, [open, projectId, defaultName]); // eslint-disable-line react-hooks/exhaustive-deps

  const save = async () => {
    setError('');
    try {
      let target = dashboardId;
      if (target === 'new') {
        if (!newDashboard.trim()) {
          setError('Name the new dashboard.');
          return;
        }
        target = (await api.createDashboard(projectId, newDashboard.trim())).dashboard.id;
      }
      await api.createInsight(projectId, { name: name.trim() || defaultName, kind, query_config: config, dashboard_id: target });
      setSaved(true);
      setTimeout(() => setOpen(false), 900);
    } catch (e) {
      setError(e instanceof Error ? e.message : 'Could not save');
    }
  };

  if (!open) {
    return (
      <Button variant="secondary" size="sm" onClick={() => setOpen(true)}>
        <LayoutDashboard className="h-3.5 w-3.5" /> Save to dashboard
      </Button>
    );
  }

  return (
    <div className="flex flex-wrap items-center gap-2 rounded-lg border border-border bg-background p-2">
      <Input value={name} onChange={(e) => setName(e.target.value)} placeholder="Insight name" className="h-8 w-56" />
      <select
        value={dashboardId}
        onChange={(e) => setDashboardId(e.target.value)}
        className="h-8 rounded border border-border bg-surface px-2 text-xs"
      >
        {dashboards.map((d) => (
          <option key={d.id} value={d.id}>
            {d.name}
          </option>
        ))}
        <option value="new">New dashboard…</option>
      </select>
      {dashboardId === 'new' && (
        <Input value={newDashboard} onChange={(e) => setNewDashboard(e.target.value)} placeholder="Dashboard name" className="h-8 w-44" />
      )}
      <Button size="sm" onClick={save} disabled={saved}>
        {saved ? <Check className="h-3.5 w-3.5" /> : null} {saved ? 'Saved' : 'Save'}
      </Button>
      <Button variant="ghost" size="sm" onClick={() => setOpen(false)}>
        Cancel
      </Button>
      {error && <span className="text-xs text-negative">{error}</span>}
    </div>
  );
}
