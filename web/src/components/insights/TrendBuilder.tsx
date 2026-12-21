import { useCallback, useEffect, useState } from 'react';
import { Play, Plus, X } from 'lucide-react';
import {
  api,
  type ChartDisplay,
  type Cohort,
  type GroupType,
  type PropertyFilter,
  type TrendMath,
  type TrendSeries,
  type TrendsReport,
  type TrendsRequest,
} from '@/lib/api';
import { Button } from '@/components/ui/button';
import { Input } from '@/components/ui/input';
import { Switch } from '@/components/ui/switch';
import { Card } from '@/components/ui/badge';
import { TrendView } from './InsightView';
import { SaveInsight } from './SaveInsight';
import { PropertyFiltersEditor } from './PropertyFiltersEditor';

const BREAKDOWN_HINTS = ['$pathname', '$browser', '$os', '$device_type', 'country', 'utm_source', '$referrer', 'person:email'];

const select = 'h-8 rounded border border-border bg-surface px-2 text-xs';

const letter = (i: number) => String.fromCharCode(65 + i);

/** Encodes a series' math, with the group type for unique groups. */
function mathValue(s: TrendSeries) {
  return s.math === 'unique_groups' ? `unique_groups:${s.math_group_type ?? ''}` : s.math;
}

export function TrendBuilder({ projectId, range }: { projectId: string; range: string }) {
  const [series, setSeries] = useState<TrendSeries[]>([{ event: '$pageview', math: 'unique_users' }]);
  const [formula, setFormula] = useState('');
  const [breakdown, setBreakdown] = useState('');
  const [interval, setInterval] = useState<TrendsRequest['interval']>('day');
  const [display, setDisplay] = useState<ChartDisplay>('line');
  const [testAccounts, setTestAccounts] = useState(true);
  const [compare, setCompare] = useState(false);
  const [filters, setFilters] = useState<PropertyFilter[]>([]);
  const [cohorts, setCohorts] = useState<Cohort[]>([]);
  const [groupTypes, setGroupTypes] = useState<GroupType[]>([]);
  const [eventNames, setEventNames] = useState<string[]>([]);
  const [report, setReport] = useState<TrendsReport | null>(null);
  const [error, setError] = useState('');
  const [loading, setLoading] = useState(false);

  useEffect(() => {
    api.listGroupTypes(projectId).then((r) => setGroupTypes(r.group_types || [])).catch(() => {});
    api.listCohorts(projectId).then((r) => setCohorts(r.cohorts || [])).catch(() => {});
    api.listEventNames(projectId, '90d').then((r) => setEventNames(r.event_names || [])).catch(() => {});
  }, [projectId]);

  useEffect(() => {
    setInterval(range === '24h' ? 'hour' : range === '90d' ? 'week' : 'day');
  }, [range]);

  const activeFilters = filters.filter((f) => (f.source === 'cohort' ? String(f.value ?? '').trim() : f.property.trim()));

  const request = (): TrendsRequest => ({
    range,
    interval,
    series: series.filter((s) => s.event.trim()),
    formulas: formula.trim() ? [formula.trim()] : [],
    breakdown: breakdown.trim() || undefined,
    breakdown_limit: 8,
    filters: activeFilters.length > 0 ? activeFilters : undefined,
    filter_test_accounts: testAccounts,
    compare_to_previous: compare,
    display,
  });

  const run = useCallback(async () => {
    setLoading(true);
    setError('');
    try {
      setReport(await api.trends(projectId, request()));
    } catch (e) {
      setError(e instanceof Error ? e.message : 'Query failed');
    } finally {
      setLoading(false);
    }
  }, [projectId, series, formula, breakdown, interval, filters, testAccounts, compare, range]); // eslint-disable-line react-hooks/exhaustive-deps

  useEffect(() => {
    run();
  }, [range, interval, testAccounts, compare]); // eslint-disable-line react-hooks/exhaustive-deps

  const update = (i: number, patch: Partial<TrendSeries>) =>
    setSeries((prev) => prev.map((s, idx) => (idx === i ? { ...s, ...patch } : s)));

  const setMath = (i: number, value: string) => {
    if (value.startsWith('unique_groups:')) {
      update(i, { math: 'unique_groups', math_group_type: value.slice('unique_groups:'.length) });
    } else {
      update(i, { math: value as TrendMath, math_group_type: undefined });
    }
  };

  const title = series.map((s) => s.event).join(' vs ');

  return (
    <Card className="space-y-4 p-4">
      <datalist id="trend-events">
        {eventNames.map((n) => (
          <option key={n} value={n} />
        ))}
      </datalist>
      <datalist id="trend-breakdowns">
        {[...BREAKDOWN_HINTS, ...groupTypes.map((g) => `group:${g.group_type}:name`)].map((n) => (
          <option key={n} value={n} />
        ))}
      </datalist>

      <div className="space-y-2">
        {series.map((s, i) => (
          <div key={i} className="flex flex-wrap items-center gap-2">
            <span className="flex h-6 w-6 items-center justify-center rounded bg-surface-elevated font-mono text-[11px] text-muted">{letter(i)}</span>
            <Input
              value={s.event}
              list="trend-events"
              onChange={(e) => update(i, { event: e.target.value })}
              placeholder="event name"
              className="h-8 w-52 font-mono"
            />
            <select value={mathValue(s)} onChange={(e) => setMath(i, e.target.value)} className={select}>
              <option value="total">Total events</option>
              <option value="unique_users">Unique people</option>
              {groupTypes.map((g) => (
                <option key={g.group_type} value={`unique_groups:${g.group_type}`}>
                  Unique {g.group_type}s
                </option>
              ))}
              <option value="unique_sessions">Unique sessions</option>
              <option value="sum">Sum of property</option>
              <option value="avg">Average of property</option>
              <option value="min">Minimum of property</option>
              <option value="max">Maximum of property</option>
            </select>
            {['sum', 'avg', 'min', 'max'].includes(s.math) && (
              <Input
                value={s.math_property ?? ''}
                onChange={(e) => update(i, { math_property: e.target.value })}
                placeholder="property"
                className="h-8 w-36 font-mono"
              />
            )}
            {series.length > 1 && (
              <button type="button" onClick={() => setSeries((prev) => prev.filter((_, idx) => idx !== i))} className="text-muted hover:text-foreground" aria-label={`Remove series ${letter(i)}`}>
                <X className="h-3.5 w-3.5" />
              </button>
            )}
          </div>
        ))}
        {series.length < 10 && (
          <Button variant="ghost" size="sm" onClick={() => setSeries((prev) => [...prev, { event: '', math: 'total' }])}>
            <Plus className="h-3.5 w-3.5" /> Add series
          </Button>
        )}
      </div>

      <div className="flex flex-wrap items-center gap-2">
        <Input value={formula} onChange={(e) => setFormula(e.target.value)} placeholder="Formula, e.g. B / A * 100" className="h-8 w-48 font-mono" />
        <Input value={breakdown} list="trend-breakdowns" onChange={(e) => setBreakdown(e.target.value)} placeholder="Breakdown by…" className="h-8 w-48 font-mono" />
        <select value={interval} onChange={(e) => setInterval(e.target.value as TrendsRequest['interval'])} className={select}>
          <option value="hour">Hourly</option>
          <option value="day">Daily</option>
          <option value="week">Weekly</option>
          <option value="month">Monthly</option>
        </select>
        <select value={display} onChange={(e) => setDisplay(e.target.value as ChartDisplay)} className={select}>
          <option value="line">Line</option>
          <option value="bar">Bars</option>
          <option value="number">Number</option>
          <option value="table">Table</option>
        </select>
        <label className="flex items-center gap-1.5 text-xs text-muted">
          <Switch checked={testAccounts} onCheckedChange={setTestAccounts} /> Hide test accounts
        </label>
        <label className="flex items-center gap-1.5 text-xs text-muted">
          <Switch checked={compare} onCheckedChange={setCompare} /> Compare to previous
        </label>
        <Button size="sm" onClick={run} disabled={loading}>
          <Play className="h-3.5 w-3.5" /> Run
        </Button>
      </div>

      <PropertyFiltersEditor
        filters={filters}
        onChange={setFilters}
        cohorts={cohorts}
        groupTypes={groupTypes}
        label="Global filters"
      />

      {error && <p className="font-mono text-xs text-negative">{error}</p>}
      {report && <TrendView key={display} report={report} display={display} height={300} />}

      <div className="flex justify-end">
        <SaveInsight projectId={projectId} kind="trends" config={request() as unknown as Record<string, unknown>} defaultName={title || 'Trend'} />
      </div>
    </Card>
  );
}
