import { useCallback, useEffect, useState } from 'react';
import { RefreshCw } from 'lucide-react';
import { api, type Cohort, type GroupType, type RetentionReport } from '@/lib/api';
import { useApp } from '@/context/AppContext';
import { Button } from '@/components/ui/button';
import { Card } from '@/components/ui/badge';
import { Input } from '@/components/ui/input';
import { Switch } from '@/components/ui/switch';
import { SaveInsight } from '@/components/insights/SaveInsight';

const selectCls = 'h-8 rounded border border-border bg-surface px-2 text-xs';

export function RetentionPage() {
  const { currentProject } = useApp();
  const [report, setReport] = useState<RetentionReport | null>(null);
  const [retentionRange, setRetentionRange] = useState('90d');
  const [granularity, setGranularity] = useState<'day' | 'week' | 'month'>('week');
  const [periods, setPeriods] = useState(8);
  const [startEvent, setStartEvent] = useState('');
  const [returnEvent, setReturnEvent] = useState('');
  const [groupType, setGroupType] = useState('');
  const [cohortId, setCohortId] = useState('');
  const [filterTestAccounts, setFilterTestAccounts] = useState(true);
  const [eventNames, setEventNames] = useState<string[]>([]);
  const [groupTypes, setGroupTypes] = useState<GroupType[]>([]);
  const [cohorts, setCohorts] = useState<Cohort[]>([]);
  const [loading, setLoading] = useState(true);

  useEffect(() => {
    if (!currentProject) return;
    api.listEventNames(currentProject.id, '90d').then((r) => setEventNames(r.event_names || [])).catch(() => {});
    api.listGroupTypes(currentProject.id).then((r) => setGroupTypes(r.group_types || [])).catch(() => {});
    api.listCohorts(currentProject.id).then((r) => setCohorts(r.cohorts || [])).catch(() => {});
  }, [currentProject]);

  const load = useCallback(async () => {
    if (!currentProject) return;
    setLoading(true);
    try {
      const data = await api.queryRetention(currentProject.id, retentionRange, periods, granularity, {
        start_event: startEvent.trim() || undefined,
        return_event: returnEvent.trim() || undefined,
        cohort_id: cohortId || undefined,
        group_type: groupType || undefined,
        filter_test_accounts: filterTestAccounts,
      });
      setReport(data);
    } finally {
      setLoading(false);
    }
  }, [currentProject, retentionRange, periods, granularity, startEvent, returnEvent, cohortId, groupType, filterTestAccounts]);

  useEffect(() => {
    load();
  }, [load]);

  if (!currentProject) return null;

  const cols = Array.from({ length: periods + 1 }, (_, i) => i);
  const unitPrefix = granularity === 'day' ? 'D' : granularity === 'month' ? 'M' : 'W';
  const unitLabel = granularity === 'day' ? 'Day' : granularity === 'month' ? 'Month' : 'Week';

  const cellBg = (pct: number) => {
    if (pct <= 0) return 'rgba(148, 163, 184, 0.04)';
    const alpha = Math.min(0.85, Math.max(0.12, (pct / 100) * 0.78));
    return `rgba(74, 123, 255, ${alpha.toFixed(2)})`;
  };

  const insightConfig = {
    range: retentionRange,
    granularity,
    periods,
    start_event: startEvent.trim() || undefined,
    return_event: returnEvent.trim() || undefined,
    cohort_id: cohortId || undefined,
    group_type: groupType || undefined,
    filter_test_accounts: filterTestAccounts,
  };

  return (
    <div className="space-y-5">
      <div className="flex flex-wrap items-center justify-between gap-3">
        <div>
          <h1 className="text-base font-semibold tracking-tight text-foreground">
            Retention Cohorts
          </h1>
          <p className="text-xs text-muted">
            Percentage of {groupType ? `${groupType}s` : 'users'} returning in subsequent {granularity}s after their starting event ({unitLabel} 0).
          </p>
        </div>
        <div className="flex items-center gap-2">
          <SaveInsight
            projectId={currentProject.id}
            kind="retention"
            config={insightConfig}
            defaultName={`${unitLabel}ly retention${startEvent ? ` (${startEvent})` : ''}`}
          />
          <Button variant="secondary" size="sm" onClick={load} disabled={loading}>
            <RefreshCw className={`h-3.5 w-3.5 ${loading ? 'animate-spin' : ''}`} />
            Refresh
          </Button>
        </div>
      </div>

      <Card className="p-4">
        <datalist id="retention-events">
          {eventNames.map((n) => (
            <option key={n} value={n} />
          ))}
        </datalist>

        <div className="flex flex-wrap items-center gap-3">
          <label className="flex items-center gap-1.5 text-xs text-muted">
            Range
            <select value={retentionRange} onChange={(e) => setRetentionRange(e.target.value)} className={selectCls}>
              <option value="7d">7d</option>
              <option value="14d">14d</option>
              <option value="30d">30d</option>
              <option value="90d">90d</option>
            </select>
          </label>

          <label className="flex items-center gap-1.5 text-xs text-muted">
            Granularity
            <select value={granularity} onChange={(e) => setGranularity(e.target.value as 'day' | 'week' | 'month')} className={selectCls}>
              <option value="day">Daily</option>
              <option value="week">Weekly</option>
              <option value="month">Monthly</option>
            </select>
          </label>

          <label className="flex items-center gap-1.5 text-xs text-muted">
            Periods
            <select value={periods} onChange={(e) => setPeriods(Number(e.target.value))} className={selectCls}>
              {[4, 6, 8, 12].map((p) => (
                <option key={p} value={p}>
                  {p}{unitPrefix.toLowerCase()}
                </option>
              ))}
            </select>
          </label>

          <label className="flex items-center gap-1.5 text-xs text-muted">
            Start event
            <Input
              list="retention-events"
              value={startEvent}
              onChange={(e) => setStartEvent(e.target.value)}
              placeholder="any event"
              className="h-8 w-36 font-mono text-xs"
            />
          </label>

          <label className="flex items-center gap-1.5 text-xs text-muted">
            Return event
            <Input
              list="retention-events"
              value={returnEvent}
              onChange={(e) => setReturnEvent(e.target.value)}
              placeholder="any event"
              className="h-8 w-36 font-mono text-xs"
            />
          </label>

          <label className="flex items-center gap-1.5 text-xs text-muted">
            Count by
            <select value={groupType} onChange={(e) => setGroupType(e.target.value)} className={selectCls}>
              <option value="">people</option>
              {groupTypes.map((g) => (
                <option key={g.group_type} value={g.group_type}>
                  {g.group_type}s
                </option>
              ))}
            </select>
          </label>

          {cohorts.length > 0 && (
            <label className="flex items-center gap-1.5 text-xs text-muted">
              Cohort
              <select value={cohortId} onChange={(e) => setCohortId(e.target.value)} className={selectCls}>
                <option value="">All</option>
                {cohorts.map((c) => (
                  <option key={c.id} value={c.id}>
                    {c.name}
                  </option>
                ))}
              </select>
            </label>
          )}

          <label className="flex items-center gap-1.5 text-xs text-muted">
            <Switch checked={filterTestAccounts} onCheckedChange={setFilterTestAccounts} /> Hide test accounts
          </label>
        </div>
      </Card>

      <Card className="overflow-hidden">
        <div className="overflow-x-auto">
          <table className="w-full border-collapse text-left text-xs">
            <thead className="border-b border-border bg-surface-elevated font-mono text-[11px] text-muted">
              <tr>
                <th className="px-3.5 py-2.5 font-medium">Cohort {unitLabel}</th>
                <th className="px-3.5 py-2.5 font-medium text-right">{groupType ? `${groupType}s` : 'Users'}</th>
                {cols.map((p) => (
                  <th key={p} className="px-2.5 py-2.5 font-medium text-center">
                    {p === 0 ? `${unitLabel} 0` : `${unitPrefix}+${p}`}
                  </th>
                ))}
              </tr>
            </thead>
            <tbody className="divide-y divide-border font-mono text-[11px]">
              {!report || report.cohorts.length === 0 ? (
                <tr>
                  <td colSpan={cols.length + 2} className="px-4 py-12 text-center font-sans text-xs text-subtle">
                    {loading
                      ? 'Calculating retention cohorts...'
                      : 'No cohort data available yet. Ingest events across days/weeks to populate the matrix.'}
                  </td>
                </tr>
              ) : (
                report.cohorts.map((c) => (
                  <tr key={c.cohort_week}>
                    <td className="px-3.5 py-2.5 text-foreground whitespace-nowrap">
                      {c.cohort_week}
                    </td>
                    <td className="px-3.5 py-2.5 text-right text-muted tabular-nums">
                      {c.cohort_size.toLocaleString()}
                    </td>
                    {cols.map((p) => {
                      const pct = c.retention[p];
                      const count = c.counts[p];
                      if (pct === undefined) {
                        return (
                          <td key={p} className="px-1.5 py-1.5 text-center text-subtle">
                            —
                          </td>
                        );
                      }
                      return (
                        <td key={p} className="p-1">
                          <div
                            title={`${count} / ${c.cohort_size} (${pct.toFixed(1)}%)`}
                            className="flex h-8 items-center justify-center rounded text-[11px] font-medium tabular-nums"
                            style={{
                              backgroundColor: cellBg(pct),
                              color: pct > 45 ? '#FFFFFF' : 'var(--fg)',
                            }}
                          >
                            {pct.toFixed(0)}%
                          </div>
                        </td>
                      );
                    })}
                  </tr>
                ))
              )}
            </tbody>
          </table>
        </div>
      </Card>
    </div>
  );
}
