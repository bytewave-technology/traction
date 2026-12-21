import { useCallback, useEffect, useState } from 'react';
import { AlertTriangle, BarChart2, Calculator, FlaskConical, Layers, Plus, Play, Pause, Rocket, Trash2 } from 'lucide-react';
import {
  apiV2,
  type Environment,
  type Experiment,
  type ExperimentResultsResponse,
  type FeatureFlagV2,
  type Metric,
  type Namespace,
} from '@/lib/api_v2';
import { useApp } from '@/context/AppContext';
import { Button } from '@/components/ui/button';
import { Input } from '@/components/ui/input';
import { Badge, Card } from '@/components/ui/badge';
import { Dialog, DialogContent, DialogHeader, DialogTitle, DialogDescription } from '@/components/ui/dialog';

export function ExperimentsPage() {
  const { currentProject } = useApp();
  const [tab, setTab] = useState<'experiments' | 'metrics' | 'namespaces' | 'power'>('experiments');
  const [envs, setEnvs] = useState<Environment[]>([]);
  const [flags, setFlags] = useState<FeatureFlagV2[]>([]);
  const [experiments, setExperiments] = useState<Experiment[]>([]);
  const [metrics, setMetrics] = useState<Metric[]>([]);
  const [namespaces, setNamespaces] = useState<Namespace[]>([]);
  const [selectedExp, setSelectedExp] = useState<ExperimentResultsResponse | null>(null);
  const [breakdown, setBreakdown] = useState('');

  // Create experiment modal
  const [createOpen, setCreateOpen] = useState(false);
  const [name, setName] = useState('');
  const [hypothesis, setHypothesis] = useState('');
  const [flagId, setFlagId] = useState('');
  const [envId, setEnvId] = useState('');
  const [primaryMetricId, setPrimaryMetricId] = useState('');
  const [guardrailId, setGuardrailId] = useState('');
  const [autoStop, setAutoStop] = useState(true);
  const [minDays, setMinDays] = useState(7);

  // Create metric form
  const [mName, setMName] = useState('');
  const [mType, setMType] = useState<Metric['type']>('binomial');
  const [mEvent, setMEvent] = useState('');
  const [mProp, setMProp] = useState('');
  const [mDir, setMDir] = useState<Metric['direction']>('increase_is_good');
  const [mGuard, setMGuard] = useState(false);

  // Namespace form
  const [nsKey, setNsKey] = useState('');
  const [nsName, setNsName] = useState('');

  // Power calculator
  const [pwBase, setPwBase] = useState('0.10');
  const [pwMde, setPwMde] = useState('15');
  const [pwResult, setPwResult] = useState<{ per_variant: number; total_required: number; estimated_days: number } | null>(null);

  const load = useCallback(async () => {
    if (!currentProject) return;
    const [eRes, mRes, nRes, envRes] = await Promise.all([
      apiV2.listExperiments(currentProject.id),
      apiV2.listMetrics(currentProject.id),
      apiV2.listNamespaces(currentProject.id),
      apiV2.listEnvironments(currentProject.id),
    ]);
    setExperiments(eRes.experiments || []);
    setMetrics(mRes.metrics || []);
    setNamespaces(nRes.namespaces || []);
    const envList = envRes.environments || [];
    setEnvs(envList);
    if (envList.length > 0 && !envId) {
      setEnvId(envList[0].id);
      const fRes = await apiV2.listFlagsV2(currentProject.id, envList[0].id);
      setFlags(fRes.flags || []);
    }
  }, [currentProject, envId]);

  useEffect(() => {
    load();
  }, [load]);

  const openResults = async (exp: Experiment, bd = breakdown) => {
    if (!currentProject) return;
    const res = await apiV2.experimentResults(currentProject.id, exp.id, bd);
    setSelectedExp(res);
  };

  const handleCreateExp = async (e: React.FormEvent) => {
    e.preventDefault();
    if (!currentProject || !name.trim() || !flagId) return;
    const flag = flags.find((f) => f.id === flagId);
    const vars = flag?.variants?.length
      ? flag.variants.map((v, i) => ({
          key: v.key,
          name: v.name || v.key,
          is_control: i === 0,
          weight_bps: Math.floor(10000 / flag.variants.length),
        }))
      : [
          { key: 'false', name: 'Control', is_control: true, weight_bps: 5000 },
          { key: 'true', name: 'Treatment', is_control: false, weight_bps: 5000 },
        ];
    const mRefs: { metric_id: string; role: string }[] = [];
    if (primaryMetricId) mRefs.push({ metric_id: primaryMetricId, role: 'primary' });
    if (guardrailId) mRefs.push({ metric_id: guardrailId, role: 'guardrail' });

    await apiV2.createExperiment(currentProject.id, {
      name: name.trim(),
      hypothesis: hypothesis.trim(),
      flag_id: flagId,
      environment_id: envId,
      variants: vars,
      metrics: mRefs,
      min_days: minDays,
      auto_stop_on_guardrail: autoStop,
    });
    setCreateOpen(false);
    setName('');
    setHypothesis('');
    await load();
  };

  const handleCreateMetric = async (e: React.FormEvent) => {
    e.preventDefault();
    if (!currentProject || !mName.trim()) return;
    await apiV2.createMetric(currentProject.id, {
      name: mName.trim(),
      type: mType,
      event_name: mEvent.trim(),
      property_name: mProp.trim(),
      direction: mDir,
      is_guardrail: mGuard,
      window_hours: 168,
    });
    setMName('');
    setMEvent('');
    setMProp('');
    await load();
  };

  const runPowerCalc = async () => {
    if (!currentProject) return;
    const res = await apiV2.powerCalc(currentProject.id, { baseline_rate: pwBase, mde_pct: pwMde });
    setPwResult(res);
  };

  if (!currentProject) return null;

  return (
    <div className="space-y-5">
      <div className="flex flex-wrap items-end justify-between gap-3">
        <div>
          <h1 className="text-xl font-normal tracking-tight text-foreground">Experiments</h1>
          <p className="mt-0.5 text-xs text-muted">
            Native Bayesian + Frequentist A/B engine running directly on Traction SQLite events.
          </p>
        </div>
        <Button size="sm" onClick={() => setCreateOpen(true)}>
          <Plus className="h-3.5 w-3.5" /> New experiment
        </Button>
      </div>

      <div className="seg-group">
        {[
          { id: 'experiments', label: `Experiments (${experiments.length})`, icon: FlaskConical },
          { id: 'metrics', label: `Metrics (${metrics.length})`, icon: BarChart2 },
          { id: 'namespaces', label: `Namespaces (${namespaces.length})`, icon: Layers },
          { id: 'power', label: 'Power Calculator', icon: Calculator },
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

      {tab === 'experiments' && (
        <div className="space-y-3">
          {experiments.length === 0 ? (
            <Card className="p-10 text-center">
              <FlaskConical className="mx-auto h-7 w-7 text-subtle" />
              <p className="mt-2 text-xs text-muted">No experiments yet. Link any Feature Flag to a primary metric and guardrails.</p>
            </Card>
          ) : (
            experiments.map((exp) => (
              <Card key={exp.id} className="p-4">
                <div className="flex flex-wrap items-center justify-between gap-3">
                  <div>
                    <div className="flex items-center gap-2">
                      <span className="text-sm font-medium text-foreground">{exp.name}</span>
                      <Badge variant={exp.status === 'running' ? 'positive' : exp.status === 'concluded' ? 'primary' : 'default'}>
                        {exp.status}
                      </Badge>
                      <code className="rounded bg-background px-1.5 py-0.5 font-mono text-[10px] text-muted">flag:{exp.flag_key || exp.flag_id}</code>
                      {exp.winner_variant && <Badge variant="positive">winner: {exp.winner_variant}</Badge>}
                    </div>
                    {exp.hypothesis && <p className="mt-1 text-xs text-muted">{exp.hypothesis}</p>}
                  </div>
                  <div className="flex items-center gap-2">
                    <Button variant="secondary" size="sm" onClick={() => openResults(exp)}>
                      <BarChart2 className="h-3.5 w-3.5" /> Results
                    </Button>
                    {exp.status !== 'running' && exp.status !== 'concluded' && (
                      <Button size="sm" onClick={async () => { await apiV2.experimentAction(currentProject.id, exp.id, 'start'); load(); }}>
                        <Play className="h-3.5 w-3.5" /> Start
                      </Button>
                    )}
                    {exp.status === 'running' && (
                      <Button variant="outline" size="sm" onClick={async () => { await apiV2.experimentAction(currentProject.id, exp.id, 'pause'); load(); }}>
                        <Pause className="h-3.5 w-3.5" /> Pause
                      </Button>
                    )}
                    <Button variant="ghost" size="icon" onClick={async () => { await apiV2.deleteExperiment(currentProject.id, exp.id); load(); }}>
                      <Trash2 className="h-3.5 w-3.5 text-muted hover:text-negative" />
                    </Button>
                  </div>
                </div>
              </Card>
            ))
          )}
        </div>
      )}

      {tab === 'metrics' && (
        <div className="grid gap-4 lg:grid-cols-2">
          <Card className="p-4 space-y-3">
            <h2 className="text-xs font-semibold text-foreground">Create Metric</h2>
            <form onSubmit={handleCreateMetric} className="space-y-2.5">
              <Input value={mName} onChange={(e) => setMName(e.target.value)} placeholder="Checkout Conversion" required />
              <div className="grid gap-2 sm:grid-cols-2">
                <select value={mType} onChange={(e) => setMType(e.target.value as Metric['type'])} className="h-8 rounded border border-border bg-surface px-2 text-xs">
                  <option value="binomial">Binomial (conversion)</option>
                  <option value="count">Count per user</option>
                  <option value="revenue">Revenue / Sum</option>
                  <option value="continuous">Continuous mean</option>
                  <option value="retention">Retention (24h+)</option>
                </select>
                <select value={mDir} onChange={(e) => setMDir(e.target.value as Metric['direction'])} className="h-8 rounded border border-border bg-surface px-2 text-xs">
                  <option value="increase_is_good">Increase is good</option>
                  <option value="decrease_is_good">Decrease is good (latency/errors)</option>
                </select>
              </div>
              <Input value={mEvent} onChange={(e) => setMEvent(e.target.value)} placeholder="Event name (e.g. subscription_created)" className="font-mono" />
              <Input value={mProp} onChange={(e) => setMProp(e.target.value)} placeholder="Numeric property (optional, e.g. amount_usd)" className="font-mono" />
              <label className="flex items-center gap-2 text-xs text-muted">
                <input type="checkbox" checked={mGuard} onChange={(e) => setMGuard(e.target.checked)} /> Guardrail metric
              </label>
              <Button type="submit" size="sm">Create Metric</Button>
            </form>
          </Card>
          <Card className="p-4 space-y-2">
            <h2 className="text-xs font-semibold text-foreground">Catalog</h2>
            {metrics.map((m) => (
              <div key={m.id} className="flex items-center justify-between rounded border border-border bg-background px-3 py-2 text-xs">
                <div>
                  <div className="flex items-center gap-2">
                    <span className="font-medium text-foreground">{m.name}</span>
                    <Badge>{m.type}</Badge>
                    {m.is_guardrail && <Badge variant="negative">guardrail</Badge>}
                  </div>
                  <span className="font-mono text-[10px] text-muted">{m.event_name || 'any'} · {m.direction}</span>
                </div>
                <Button variant="ghost" size="icon" onClick={async () => { await apiV2.deleteMetric(currentProject.id, m.id); load(); }}>
                  <Trash2 className="h-3.5 w-3.5" />
                </Button>
              </div>
            ))}
          </Card>
        </div>
      )}

      {tab === 'namespaces' && (
        <div className="grid gap-4 lg:grid-cols-2">
          <Card className="p-4 space-y-2.5">
            <h2 className="text-xs font-semibold text-foreground">Mutual Exclusion Namespace</h2>
            <Input value={nsKey} onChange={(e) => setNsKey(e.target.value)} placeholder="pricing_tests" className="font-mono" />
            <Input value={nsName} onChange={(e) => setNsName(e.target.value)} placeholder="Pricing Tests Layer" />
            <Button
              size="sm"
              onClick={async () => {
                if (!nsKey.trim()) return;
                await apiV2.createNamespace(currentProject.id, { key: nsKey.trim(), name: nsName.trim() || nsKey.trim() });
                setNsKey('');
                setNsName('');
                load();
              }}
            >
              Create Namespace
            </Button>
          </Card>
          <Card className="p-4 space-y-2">
            {namespaces.map((ns) => (
              <div key={ns.id} className="rounded border border-border bg-background p-2.5 text-xs">
                <code className="font-mono font-semibold text-foreground">{ns.key}</code>
                <p className="text-[11px] text-muted">{ns.name} · {Object.keys(ns.allocations || {}).length} active experiments</p>
              </div>
            ))}
          </Card>
        </div>
      )}

      {tab === 'power' && (
        <Card className="max-w-lg p-5 space-y-3">
          <h2 className="text-xs font-semibold text-foreground">Sample Size & Duration Calculator</h2>
          <div className="grid gap-3 sm:grid-cols-2">
            <div>
              <label className="text-[11px] text-muted">Baseline rate (0..1)</label>
              <Input value={pwBase} onChange={(e) => setPwBase(e.target.value)} className="font-mono" />
            </div>
            <div>
              <label className="text-[11px] text-muted">Min Detectable Effect (%)</label>
              <Input value={pwMde} onChange={(e) => setPwMde(e.target.value)} className="font-mono" />
            </div>
          </div>
          <Button size="sm" onClick={runPowerCalc}>Calculate</Button>
          {pwResult && (
            <div className="rounded border border-border bg-background p-3 font-mono text-xs space-y-1">
              <div>Per variant: <strong className="text-foreground">{pwResult.per_variant.toLocaleString()} users</strong></div>
              <div>Total (2 variants): <strong className="text-foreground">{pwResult.total_required.toLocaleString()} users</strong></div>
              {pwResult.estimated_days > 0 && <div>Estimated runtime: <strong className="text-primary">{pwResult.estimated_days} days</strong></div>}
            </div>
          )}
        </Card>
      )}

      {/* CREATE EXPERIMENT DIALOG */}
      <Dialog open={createOpen} onOpenChange={setCreateOpen}>
        <DialogContent className="max-w-lg">
          <DialogHeader>
            <DialogTitle>New Experiment</DialogTitle>
            <DialogDescription>Starting automatically enables and splits traffic on the linked Feature Flag.</DialogDescription>
          </DialogHeader>
          <form onSubmit={handleCreateExp} className="space-y-3">
            <Input value={name} onChange={(e) => setName(e.target.value)} placeholder="New Onboarding CTA" required />
            <Input value={hypothesis} onChange={(e) => setHypothesis(e.target.value)} placeholder="Hypothesis: shorter form lifts activation by 15%" />
            <div className="grid gap-2 sm:grid-cols-2">
              <select value={envId} onChange={(e) => setEnvId(e.target.value)} className="h-8 rounded border border-border bg-surface px-2 text-xs">
                {envs.map((ev) => <option key={ev.id} value={ev.id}>{ev.name}</option>)}
              </select>
              <select value={flagId} onChange={(e) => setFlagId(e.target.value)} className="h-8 rounded border border-border bg-surface px-2 font-mono text-xs" required>
                <option value="">Select flag...</option>
                {flags.map((f) => <option key={f.id} value={f.id}>{f.key}</option>)}
              </select>
            </div>
            <div className="grid gap-2 sm:grid-cols-2">
              <select value={primaryMetricId} onChange={(e) => setPrimaryMetricId(e.target.value)} className="h-8 rounded border border-border bg-surface px-2 text-xs">
                <option value="">Primary metric...</option>
                {metrics.map((m) => <option key={m.id} value={m.id}>{m.name}</option>)}
              </select>
              <select value={guardrailId} onChange={(e) => setGuardrailId(e.target.value)} className="h-8 rounded border border-border bg-surface px-2 text-xs">
                <option value="">Guardrail metric (opt)...</option>
                {metrics.map((m) => <option key={m.id} value={m.id}>{m.name}</option>)}
              </select>
            </div>
            <div className="flex items-center justify-between text-xs">
              <label className="flex items-center gap-2 text-muted">
                <input type="checkbox" checked={autoStop} onChange={(e) => setAutoStop(e.target.checked)} /> Auto-stop & disable flag on guardrail degradation
              </label>
              <Input type="number" value={minDays} onChange={(e) => setMinDays(Number(e.target.value))} className="w-20 font-mono" />
            </div>
            <div className="flex justify-end gap-2">
              <Button type="button" variant="outline" onClick={() => setCreateOpen(false)}>Cancel</Button>
              <Button type="submit">Create Experiment</Button>
            </div>
          </form>
        </DialogContent>
      </Dialog>

      {/* LIVE RESULTS DIALOG */}
      <Dialog open={Boolean(selectedExp)} onOpenChange={(o) => !o && setSelectedExp(null)}>
        <DialogContent className="max-w-3xl max-h-[90vh] overflow-y-auto">
          {selectedExp && (
            <>
              <DialogHeader>
                <DialogTitle>{selectedExp.experiment.name} — Live Results</DialogTitle>
                <DialogDescription>
                  {selectedExp.health.total_users} exposed users · {selectedExp.elapsed_days}d elapsed
                </DialogDescription>
              </DialogHeader>
              <div className="space-y-3">
                {/* Health Badges */}
                <div className="flex flex-wrap items-center gap-2">
                  <Badge variant={selectedExp.srm.mismatch ? 'negative' : 'positive'}>
                    SRM {selectedExp.srm.mismatch ? 'DETECTED' : 'OK'} (p={selectedExp.srm.p_value.toFixed(4)})
                  </Badge>
                  {selectedExp.health.multiple_exposed > 0 && (
                    <Badge variant="negative">{selectedExp.health.multiple_exposed} contaminated users excluded</Badge>
                  )}
                  <select
                    value={breakdown}
                    onChange={(e) => {
                      setBreakdown(e.target.value);
                      openResults(selectedExp.experiment, e.target.value);
                    }}
                    className="h-7 rounded border border-border bg-background px-2 text-xs"
                  >
                    <option value="">No breakdown</option>
                    <option value="device_type">Device</option>
                    <option value="country">Country</option>
                    <option value="utm_source">UTM Source</option>
                  </select>
                </div>

                {selectedExp.peeking_warning && (
                  <div className="flex items-center gap-2 rounded border border-amber-500/30 bg-amber-500/10 px-3 py-2 text-xs text-amber-300">
                    <AlertTriangle className="h-4 w-4 shrink-0" /> {selectedExp.peeking_warning}
                  </div>
                )}

                {selectedExp.metrics.map((mr) => (
                  <Card key={mr.metric.id} className="p-3 space-y-2">
                    <div className="flex items-center justify-between">
                      <div className="flex items-center gap-2">
                        <span className="text-xs font-semibold text-foreground">{mr.metric.name}</span>
                        <Badge variant={mr.role === 'guardrail' ? 'negative' : 'primary'}>{mr.role}</Badge>
                      </div>
                      {mr.has_warning && <span className="text-xs text-negative">{mr.warning_text}</span>}
                    </div>
                    <table className="w-full text-xs">
                      <thead className="text-left text-[10px] uppercase text-subtle">
                        <tr>
                          <th className="py-1">Variant</th>
                          <th>Users</th>
                          <th>Rate / Mean</th>
                          <th>Lift %</th>
                          <th>Chance to Beat (Bayes)</th>
                          <th>p-value</th>
                          <th></th>
                        </tr>
                      </thead>
                      <tbody>
                        <tr className="border-t border-border font-mono">
                          <td className="py-1.5">{mr.control.variant_key} (ctrl)</td>
                          <td>{mr.control.users}</td>
                          <td>{(mr.control.rate_or_mean * 100).toFixed(2)}%</td>
                          <td>—</td>
                          <td>baseline</td>
                          <td>—</td>
                          <td />
                        </tr>
                        {mr.variants.map((v) => (
                          <tr key={v.variant_key} className="border-t border-border font-mono">
                            <td className="py-1.5">
                              {v.variant_key}{' '}
                              {v.is_winner && <Badge variant="positive">winner</Badge>}
                              {v.is_harmful && <Badge variant="negative">harmful</Badge>}
                            </td>
                            <td>{v.users}</td>
                            <td>{(v.rate_or_mean * 100).toFixed(2)}%</td>
                            <td className={v.relative_lift_pct >= 0 ? 'text-positive' : 'text-negative'}>
                              {v.relative_lift_pct > 0 ? '+' : ''}
                              {v.relative_lift_pct}%
                            </td>
                            <td className="font-semibold text-primary">{(v.chance_to_beat_control * 100).toFixed(1)}%</td>
                            <td>{v.p_value.toFixed(4)}</td>
                            <td className="text-right">
                              <Button
                                size="sm"
                                variant="secondary"
                                onClick={async () => {
                                  await apiV2.experimentAction(currentProject.id, selectedExp.experiment.id, 'ship', { variant_key: v.variant_key });
                                  setSelectedExp(null);
                                  load();
                                }}
                              >
                                <Rocket className="h-3 w-3" /> Ship 100%
                              </Button>
                            </td>
                          </tr>
                        ))}
                      </tbody>
                    </table>
                  </Card>
                ))}
              </div>
            </>
          )}
        </DialogContent>
      </Dialog>
    </div>
  );
}
