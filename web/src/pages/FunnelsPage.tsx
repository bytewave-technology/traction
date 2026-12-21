import { useCallback, useEffect, useState } from 'react';
import { Bar, BarChart, CartesianGrid, Cell, ResponsiveContainer, Tooltip, XAxis, YAxis } from 'recharts';
import { ArrowDown, Play, Plus, Trash2 } from 'lucide-react';
import { api, type FunnelReport, type GroupType } from '@/lib/api';
import { useApp } from '@/context/AppContext';
import { formatDuration, formatNumber } from '@/lib/utils';
import { Button } from '@/components/ui/button';
import { Card } from '@/components/ui/badge';
import { Input } from '@/components/ui/input';
import { Switch } from '@/components/ui/switch';
import { SaveInsight } from '@/components/insights/SaveInsight';

export function FunnelsPage() {
  const { currentProject, range } = useApp();
  const [availableNames, setAvailableNames] = useState<string[]>([]);
  const [steps, setSteps] = useState<string[]>(['$pageview', 'test_event_verified']);
  const [report, setReport] = useState<FunnelReport | null>(null);
  const [loading, setLoading] = useState(false);
  const [error, setError] = useState('');
  const [groupTypes, setGroupTypes] = useState<GroupType[]>([]);
  const [countBy, setCountBy] = useState('');
  const [testAccounts, setTestAccounts] = useState(true);

  useEffect(() => {
    if (!currentProject) return;
    api.listGroupTypes(currentProject.id).then((r) => setGroupTypes(r.group_types || [])).catch(() => {});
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
      const data = await api.queryFunnel(currentProject.id, {
        steps: cleaned,
        range,
        order_mode: 'strict',
        group_type: countBy || undefined,
        filter_test_accounts: testAccounts,
      });
      setReport(data.overall);
    } catch (e) {
      setError(e instanceof Error ? e.message : 'Failed to compute funnel');
    } finally {
      setLoading(false);
    }
  }, [currentProject, steps, range, countBy, testAccounts]);

  useEffect(() => {
    if (currentProject) {
      runFunnel();
    }
  }, [currentProject, range, countBy, testAccounts]);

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

  return (
    <div className="space-y-6">
      <div className="flex flex-wrap items-center justify-between gap-3">
        <div>
          <h1 className="text-base font-semibold tracking-tight text-foreground">Funnels</h1>
          <p className="text-xs text-muted">
            Measure sequential user conversion and step-by-step drop-off across 2 to 5 events.
          </p>
        </div>
        <Button size="sm" onClick={runFunnel} disabled={loading}>
          <Play className="h-3.5 w-3.5" />
          {loading ? 'Calculating...' : 'Run Funnel'}
        </Button>
      </div>

      {/* Step Builder */}
      <Card className="p-4">
        <div className="mb-3 flex items-center justify-between">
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
        <div className="mt-3 flex flex-wrap items-center gap-3">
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
            <Switch checked={testAccounts} onCheckedChange={setTestAccounts} /> Hide test accounts
          </label>
          <div className="ml-auto">
            <SaveInsight
              projectId={currentProject.id}
              kind="funnel"
              config={{
                steps: steps.map((st) => st.trim()).filter(Boolean),
                range,
                order_mode: 'strict',
                group_type: countBy || undefined,
                filter_test_accounts: testAccounts,
              }}
              defaultName={steps.filter(Boolean).join(' → ')}
            />
          </div>
        </div>
        {error && <p className="mt-2 text-xs text-negative">{error}</p>}
      </Card>

      {/* Results */}
      {report && (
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
                      {formatNumber(st.users_count)} users
                    </div>
                  </div>
                </div>
              ))}
            </div>
          </Card>
        </div>
      )}
    </div>
  );
}
