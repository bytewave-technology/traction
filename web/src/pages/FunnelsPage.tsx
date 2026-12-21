import { useCallback, useEffect, useState } from 'react';
import { Bar, BarChart, CartesianGrid, Cell, ResponsiveContainer, Tooltip, XAxis, YAxis } from 'recharts';
import { ArrowDown, Play, Plus, Trash2 } from 'lucide-react';
import { api, type Cohort, type FunnelBreakdownReport, type GroupType, type PropertyFilter } from '@/lib/api';
import { useApp } from '@/context/AppContext';
import { formatDuration, formatNumber } from '@/lib/utils';
import { Button } from '@/components/ui/button';
import { Badge, Card } from '@/components/ui/badge';
import { Input } from '@/components/ui/input';
import { Switch } from '@/components/ui/switch';
import { SaveInsight } from '@/components/insights/SaveInsight';
import { PropertyFiltersEditor } from '@/components/insights/PropertyFiltersEditor';

const FUNNEL_BREAKDOWN_HINTS = [
  'device_type',
  'country',
  'utm_source',
  'browser',
  'os',
  'prop:plan',
  'flag:new-checkout',
  'person:email',
];

const WINDOW_OPTIONS = [
  { label: 'Entire range', seconds: 0 },
  { label: '1 hour', seconds: 3600 },
  { label: '24 hours', seconds: 86400 },
  { label: '7 days', seconds: 604800 },
  { label: '30 days', seconds: 2592000 },
];

export function FunnelsPage() {
  const { currentProject, range } = useApp();
  const [availableNames, setAvailableNames] = useState<string[]>([]);
  const [steps, setSteps] = useState<string[]>(['$pageview', 'test_event_verified']);
  const [fullReport, setFullReport] = useState<FunnelBreakdownReport | null>(null);
  const [loading, setLoading] = useState(false);
  const [error, setError] = useState('');
  const [groupTypes, setGroupTypes] = useState<GroupType[]>([]);
  const [cohorts, setCohorts] = useState<Cohort[]>([]);
  const [countBy, setCountBy] = useState('');
  const [orderMode, setOrderMode] = useState<'strict' | 'any'>('strict');
  const [windowSeconds, setWindowSeconds] = useState(0);
  const [breakdown, setBreakdown] = useState('');
  const [cohortId, setCohortId] = useState('');
  const [filters, setFilters] = useState<PropertyFilter[]>([]);
  const [testAccounts, setTestAccounts] = useState(true);

  useEffect(() => {
    if (!currentProject) return;
    api.listGroupTypes(currentProject.id).then((r) => setGroupTypes(r.group_types || [])).catch(() => {});
    api.listCohorts(currentProject.id).then((r) => setCohorts(r.cohorts || [])).catch(() => {});
  }, [currentProject]);

  useEffect(() => {
    if (!currentProject) return;
    api
      .listEventNames(currentProject.id, range)
      .then((res) => {
        const names = res.event_names || [];
        setAvailableNames(names);
        if (names.length >= 2) {
          setSteps((prev) =>
            prev[0] === '$pageview' && prev[1] === 'test_event_verified'
              ? [names[0], names[1]]
              : prev
          );
        }
      })
      .catch(() => {});
  }, [currentProject, range]);

  const activeFilters = filters.filter((f) => (f.source === 'cohort' ? String(f.value ?? '').trim() : f.property.trim()));

  const buildConfig = () => ({
    steps: steps.map((s) => s.trim()).filter(Boolean),
    range,
    window_seconds: windowSeconds > 0 ? windowSeconds : undefined,
    order_mode: orderMode,
    breakdown: breakdown.trim() || undefined,
    cohort_id: cohortId || undefined,
    filters: activeFilters.length > 0 ? activeFilters : undefined,
    group_type: countBy || undefined,
    filter_test_accounts: testAccounts,
  });

  const runFunnel = useCallback(async () => {
    if (!currentProject) return;
    const cleaned = steps.map((s) => s.trim()).filter(Boolean);
    if (cleaned.length < 2) {
      setError('Define at least 2 event steps.');
      return;
    }
    setLoading(true);
    setError('');
    try {
      const data = await api.queryFunnel(currentProject.id, buildConfig());
      setFullReport(data);
    } catch (e) {
      setError(e instanceof Error ? e.message : 'Failed to compute funnel');
    } finally {
      setLoading(false);
    }
  }, [currentProject, steps, range, windowSeconds, orderMode, breakdown, cohortId, filters, countBy, testAccounts]); // eslint-disable-line react-hooks/exhaustive-deps

  useEffect(() => {
    if (currentProject) {
      runFunnel();
    }
  }, [currentProject, range, countBy, orderMode, windowSeconds, cohortId, testAccounts]); // eslint-disable-line react-hooks/exhaustive-deps

  const updateStep = (idx: number, val: string) => {
    setSteps((prev) => prev.map((s, i) => (i === idx ? val : s)));
  };

  const addStep = () => {
    if (steps.length >= 5) return;
    setSteps((prev) => [...prev, availableNames[prev.length] || '']);
  };

  const removeStep = (idx: number) => {
    if (steps.length <= 2) return;
    setSteps((prev) => prev.filter((_, i) => i !== idx));
  };

  if (!currentProject) return null;

  const report = fullReport?.overall ?? null;
  const breakdownEntries = Object.entries(fullReport?.breakdowns ?? {});
  const dropOffEntries = Object.entries(fullReport?.drop_off_sessions ?? {}).filter(([, ids]) => ids.length > 0);

  return (
    <div className="space-y-6">
      <div className="flex flex-wrap items-center justify-between gap-3">
        <div>
          <h1 className="text-base font-semibold tracking-tight text-foreground">Funnels</h1>
          <p className="text-xs text-muted">
            Measure sequential or unordered conversion, breakdowns, filters, and step drop-offs across 2 to 5 events.
          </p>
        </div>
        <Button size="sm" onClick={runFunnel} disabled={loading}>
          <Play className="h-3.5 w-3.5" />
          {loading ? 'Calculating...' : 'Run Funnel'}
        </Button>
      </div>

      {/* Step Builder */}
      <Card className="space-y-3 p-4">
        <div className="flex items-center justify-between">
          <span className="text-xs font-semibold text-foreground">Funnel Steps</span>
          {steps.length < 5 && (
            <Button variant="secondary" size="sm" onClick={addStep}>
              <Plus className="h-3.5 w-3.5" />
              Add Step
            </Button>
          )}
        </div>

        <datalist id="funnel-event-names">
          {availableNames.map((n) => (
            <option key={n} value={n} />
          ))}
        </datalist>
        <datalist id="funnel-breakdowns">
          {[...FUNNEL_BREAKDOWN_HINTS, ...groupTypes.map((g) => `group:${g.group_type}:name`)].map((n) => (
            <option key={n} value={n} />
          ))}
        </datalist>

        <div className="space-y-2">
          {steps.map((step, idx) => (
            <div key={idx} className="flex items-center gap-2">
              <span className="flex h-6 w-6 shrink-0 items-center justify-center rounded border border-border bg-surface-elevated font-mono text-[11px] text-muted">
                {idx + 1}
              </span>
              <Input
                list="funnel-event-names"
                value={step}
                onChange={(e) => updateStep(idx, e.target.value)}
                placeholder="Event name (e.g. $pageview, signup_completed)"
                className="font-mono"
              />
              {steps.length > 2 && (
                <Button variant="ghost" size="icon" onClick={() => removeStep(idx)}>
                  <Trash2 className="h-3.5 w-3.5 text-muted hover:text-negative" />
                </Button>
              )}
            </div>
          ))}
        </div>

        <div className="flex flex-wrap items-center gap-3 pt-1">
          <label className="flex items-center gap-1.5 text-xs text-muted">
            Count
            <select value={countBy} onChange={(e) => setCountBy(e.target.value)} className="h-8 rounded border border-border bg-surface px-2 text-xs">
              <option value="">people</option>
              {groupTypes.map((g) => (
                <option key={g.group_type} value={g.group_type}>
                  {g.group_type}s
                </option>
              ))}
            </select>
          </label>

          <label className="flex items-center gap-1.5 text-xs text-muted">
            Order
            <select value={orderMode} onChange={(e) => setOrderMode(e.target.value as 'strict' | 'any')} className="h-8 rounded border border-border bg-surface px-2 text-xs">
              <option value="strict">Sequential</option>
              <option value="any">Any order</option>
            </select>
          </label>

          <label className="flex items-center gap-1.5 text-xs text-muted">
            Window
            <select value={windowSeconds} onChange={(e) => setWindowSeconds(Number(e.target.value))} className="h-8 rounded border border-border bg-surface px-2 text-xs">
              {WINDOW_OPTIONS.map((w) => (
                <option key={w.seconds} value={w.seconds}>
                  {w.label}
                </option>
              ))}
            </select>
          </label>

          <label className="flex items-center gap-1.5 text-xs text-muted">
            Breakdown
            <Input
              list="funnel-breakdowns"
              value={breakdown}
              onChange={(e) => setBreakdown(e.target.value)}
              placeholder="device_type, country…"
              className="h-8 w-40 font-mono text-xs"
            />
          </label>

          {cohorts.length > 0 && (
            <label className="flex items-center gap-1.5 text-xs text-muted">
              Cohort
              <select value={cohortId} onChange={(e) => setCohortId(e.target.value)} className="h-8 rounded border border-border bg-surface px-2 text-xs">
                <option value="">All users</option>
                {cohorts.map((c) => (
                  <option key={c.id} value={c.id}>
                    {c.name}
                  </option>
                ))}
              </select>
            </label>
          )}

          <label className="flex items-center gap-1.5 text-xs text-muted">
            <Switch checked={testAccounts} onCheckedChange={setTestAccounts} /> Hide test accounts
          </label>

          <div className="ml-auto">
            <SaveInsight
              projectId={currentProject.id}
              kind="funnel"
              config={buildConfig()}
              defaultName={steps.filter(Boolean).join(' → ')}
            />
          </div>
        </div>

        <PropertyFiltersEditor
          filters={filters}
          onChange={setFilters}
          cohorts={cohorts}
          groupTypes={groupTypes}
        />

        {error && <p className="text-xs text-negative">{error}</p>}
      </Card>

      {/* Results */}
      {report && (
        <div className="space-y-4">
          <div className="grid gap-4 lg:grid-cols-3">
            <Card className="p-5 lg:col-span-2">
              <div className="mb-4 flex items-center justify-between">
                <h2 className="text-xs font-semibold text-foreground">Conversion Chart</h2>
                <span className="font-mono text-xs text-primary tabular-nums">
                  Overall: {report.overall_conversion.toFixed(1)}%
                </span>
              </div>
              <div className="h-64">
                <ResponsiveContainer width="100%" height="100%">
                  <BarChart data={report.steps} margin={{ top: 8, right: 12, left: -16, bottom: 0 }}>
                    <CartesianGrid strokeDasharray="3 3" stroke="rgba(148,163,184,0.12)" vertical={false} />
                    <XAxis
                      dataKey="event_name"
                      tick={{ fontSize: 11, fill: '#9398A2' }}
                      axisLine={false}
                      tickLine={false}
                    />
                    <YAxis
                      tick={{ fontSize: 11, fill: '#9398A2' }}
                      axisLine={false}
                      tickLine={false}
                      unit="%"
                      domain={[0, 100]}
                    />
                    <Tooltip
                      contentStyle={{
                        backgroundColor: '#0F1012',
                        border: '1px solid rgba(255,255,255,0.12)',
                        borderRadius: '8px',
                        fontSize: '12px',
                        color: '#F2F3F5',
                      }}
                      formatter={(val: number) => [`${val.toFixed(1)}%`, 'Conversion']}
                    />
                    <Bar dataKey="conversion_rate" radius={[4, 4, 0, 0]} maxBarSize={56}>
                      {report.steps.map((_, i) => (
                        <Cell key={i} fill="#4A7BFF" fillOpacity={Math.max(0.35, 1 - i * 0.14)} />
                      ))}
                    </Bar>
                  </BarChart>
                </ResponsiveContainer>
              </div>
            </Card>

            <Card className="p-5 space-y-3">
              <h2 className="text-xs font-semibold text-foreground">Step Breakdown</h2>
              <div className="space-y-2.5">
                {report.steps.map((st, idx) => (
                  <div key={st.step_index}>
                    {idx > 0 && (
                      <div className="my-1.5 flex items-center justify-between px-2 text-[10px] font-mono text-subtle">
                        <span className="flex items-center gap-1">
                          <ArrowDown className="h-3 w-3" />
                          Drop-off: <span className="text-negative">{st.drop_off_rate.toFixed(1)}%</span>
                        </span>
                        <span>Median: {formatDuration(st.median_time_seconds)}</span>
                      </div>
                    )}
                    <div className="rounded-md border border-border bg-background p-3">
                      <div className="flex items-center justify-between gap-2">
                        <span className="truncate font-mono text-xs text-foreground">
                          {idx + 1}. {st.event_name}
                        </span>
                        <span className="font-mono text-xs font-semibold text-primary tabular-nums">
                          {st.conversion_rate.toFixed(1)}%
                        </span>
                      </div>
                      <div className="mt-1 font-mono text-[11px] text-muted tabular-nums">
                        {formatNumber(st.users_count)} {countBy ? `${countBy}s` : 'users'}
                      </div>
                    </div>
                  </div>
                ))}
              </div>
            </Card>
          </div>

          {breakdownEntries.length > 0 && (
            <Card className="overflow-hidden">
              <div className="border-b border-border bg-surface-elevated px-4 py-2.5 text-xs font-semibold text-foreground">
                Breakdown: <span className="font-mono text-primary">{breakdown}</span>
              </div>
              <div className="overflow-x-auto">
                <table className="w-full text-left text-xs">
                  <thead className="border-b border-border bg-surface text-[11px] font-mono text-muted">
                    <tr>
                      <th className="px-4 py-2 font-medium">Value</th>
                      {report.steps.map((s) => (
                        <th key={s.step_index} className="px-3 py-2 text-right font-medium">
                          {s.step_index + 1}. {s.event_name}
                        </th>
                      ))}
                      <th className="px-4 py-2 text-right font-medium">Overall</th>
                    </tr>
                  </thead>
                  <tbody className="divide-y divide-border font-mono text-[11px]">
                    {breakdownEntries.map(([val, sub]) => (
                      <tr key={val} className="hover:bg-surface-elevated/40">
                        <td className="px-4 py-2 text-foreground">{val || '(empty)'}</td>
                        {sub.steps.map((s) => (
                          <td key={s.step_index} className="px-3 py-2 text-right tabular-nums text-muted">
                            {formatNumber(s.users_count)} <span className="text-subtle">({s.conversion_rate.toFixed(1)}%)</span>
                          </td>
                        ))}
                        <td className="px-4 py-2 text-right font-semibold tabular-nums text-primary">
                          {sub.overall_conversion.toFixed(1)}%
                        </td>
                      </tr>
                    ))}
                  </tbody>
                </table>
              </div>
            </Card>
          )}

          {dropOffEntries.length > 0 && (
            <Card className="p-4 space-y-3">
              <h2 className="text-xs font-semibold text-foreground">Sample Drop-Off Sessions / Actors</h2>
              <div className="space-y-2">
                {dropOffEntries.map(([stepIdx, ids]) => {
                  const idx = Number(stepIdx);
                  const stepName = report.steps[idx]?.event_name ?? `Step ${idx + 1}`;
                  return (
                    <div key={stepIdx} className="space-y-1">
                      <div className="text-[11px] text-muted">
                        Dropped before <span className="font-mono text-foreground">{idx + 1}. {stepName}</span> ({ids.length} sampled)
                      </div>
                      <div className="flex flex-wrap gap-1.5">
                        {ids.slice(0, 12).map((id) => (
                          <Badge key={id} className="font-mono text-[10px]">
                            {id}
                          </Badge>
                        ))}
                      </div>
                    </div>
                  );
                })}
              </div>
            </Card>
          )}
        </div>
      )}
    </div>
  );
}
