import { useCallback, useEffect, useState } from 'react';
import {
  AlertTriangle,
  Check,
  Code2,
  Copy,
  Flag,
  History,
  Layers,
  Pencil,
  Play,
  Plus,
  RotateCcw,
  ShieldAlert,
  Trash2,
} from 'lucide-react';
import {
  api,
  type Environment,
  type EvalTraceResult,
  type FeatureFlag,
  type FlagCondition,
  type FlagOverride,
  type FlagPrerequisite,
  type FlagRevision,
  type FlagRuleGroup,
  type FlagSegment,
  type FlagVariant,
} from '@/lib/api';
import { useApp } from '@/context/AppContext';
import { Button } from '@/components/ui/button';
import { Input } from '@/components/ui/input';
import { Switch } from '@/components/ui/switch';
import { Slider } from '@/components/ui/slider';
import { Badge, Card } from '@/components/ui/badge';
import { Dialog, DialogContent, DialogDescription, DialogHeader, DialogTitle } from '@/components/ui/dialog';

const OPERATORS = [
  'equals',
  'not_equals',
  'contains',
  'not_contains',
  'starts_with',
  'ends_with',
  'regex',
  'in',
  'not_in',
  'gt',
  'gte',
  'lt',
  'lte',
  'semver_gte',
  'semver_lt',
  'exists',
  'not_exists',
  'is_true',
  'is_false',
  'in_segment',
  'in_cohort',
];

export function FlagsPage() {
  const { currentProject, newFlagTrigger } = useApp();
  const [tab, setTab] = useState<'flags' | 'segments' | 'playground' | 'sdks'>('flags');
  const [envs, setEnvs] = useState<Environment[]>([]);
  const [envId, setEnvId] = useState('');
  const [flags, setFlags] = useState<FeatureFlag[]>([]);
  const [segments, setSegments] = useState<FlagSegment[]>([]);
  const [groupTypes, setGroupTypes] = useState<string[]>([]);
  const [copiedKey, setCopiedKey] = useState('');

  // Create / Edit Modal
  const [modalOpen, setModalOpen] = useState(false);
  const [editing, setEditing] = useState<FeatureFlag | null>(null);
  const [keyVal, setKeyVal] = useState('');
  const [nameVal, setNameVal] = useState('');
  const [descVal, setDescVal] = useState('');
  const [typeVal, setTypeVal] = useState<'boolean' | 'string' | 'number' | 'json'>('boolean');
  const [hashAttr, setHashAttr] = useState('distinct_id');
  const [isKillSwitch, setIsKillSwitch] = useState(false);
  const [enabledVal, setEnabledVal] = useState(true);
  const [rolloutPct, setRolloutPct] = useState(100);
  const [variantsVal, setVariantsVal] = useState<FlagVariant[]>([
    { key: 'false', name: 'Off', value: false },
    { key: 'true', name: 'On', value: true },
  ]);
  const [defaultVariant, setDefaultVariant] = useState('true');
  const [offVariant, setOffVariant] = useState('false');
  const [rulesVal, setRulesVal] = useState<FlagRuleGroup[]>([]);
  const [overridesVal, setOverridesVal] = useState<FlagOverride[]>([]);
  const [prereqsVal, setPrereqsVal] = useState<FlagPrerequisite[]>([]);
  const [reasonVal, setReasonVal] = useState('');
  const [saving, setSaving] = useState(false);
  const [formErr, setFormErr] = useState('');

  // History Modal
  const [histFlag, setHistFlag] = useState<FeatureFlag | null>(null);
  const [revisions, setRevisions] = useState<FlagRevision[]>([]);

  // Segment Modal
  const [segKey, setSegKey] = useState('');
  const [segName, setSegName] = useState('');
  const [segInc, setSegInc] = useState('');
  const [segCondProp, setSegCondProp] = useState('email');
  const [segCondOp, setSegCondOp] = useState('ends_with');
  const [segCondVal, setSegCondVal] = useState('');

  // Playground state
  const [pgFlagKey, setPgFlagKey] = useState('');
  const [pgUser, setPgUser] = useState('usr_demo_42');
  const [pgProps, setPgProps] = useState('{\n  "email": "dev@acme.io",\n  "plan": "pro",\n  "app_version": "2.1.0"\n}');
  const [pgResult, setPgResult] = useState<EvalTraceResult | null>(null);
  const [pgAll, setPgAll] = useState<Record<string, EvalTraceResult> | null>(null);

  // A condition reads the person's properties, or a group's ("group:workspace"):
  // every condition of a rule must hold.
  const sourcesFor = (current?: string) => {
    const known = groupTypes.map((g) => `group:${g}`);
    return current && current.startsWith('group:') && !known.includes(current) ? [...known, current] : known;
  };
  const setCondition = (rIdx: number, cIdx: number, change: Partial<FlagCondition>) =>
    setRulesVal((p) => p.map((x, j) => (j === rIdx ? { ...x, conditions: x.conditions.map((cc, k) => (k === cIdx ? { ...cc, ...change } : cc)) } : x)));

  const loadEnvs = useCallback(async () => {
    if (!currentProject) return;
    const res = await api.listEnvironments(currentProject.id);
    const list = res.environments || [];
    setEnvs(list);
    if (list.length > 0 && (!envId || !list.some((e) => e.id === envId))) {
      setEnvId(list[0].id);
    }
  }, [currentProject, envId]);

  const loadData = useCallback(async () => {
    if (!currentProject || !envId) return;
    const [fRes, sRes, gRes] = await Promise.all([
      api.listFlags(currentProject.id, envId),
      api.listSegments(currentProject.id),
      api.listGroupTypes(currentProject.id).catch(() => ({ group_types: [] })),
    ]);
    setFlags(fRes.flags || []);
    setSegments(sRes.segments || []);
    setGroupTypes((gRes.group_types || []).map((g) => g.group_type));
  }, [currentProject, envId]);

  useEffect(() => {
    loadEnvs();
  }, [loadEnvs]);

  useEffect(() => {
    loadData();
  }, [loadData]);

  const openCreate = useCallback(() => {
    setEditing(null);
    setKeyVal('');
    setNameVal('');
    setDescVal('');
    setTypeVal('boolean');
    setHashAttr('distinct_id');
    setIsKillSwitch(false);
    setEnabledVal(true);
    setRolloutPct(100);
    setVariantsVal([
      { key: 'false', name: 'Off', value: false },
      { key: 'true', name: 'On', value: true },
    ]);
    setDefaultVariant('true');
    setOffVariant('false');
    setRulesVal([]);
    setOverridesVal([]);
    setPrereqsVal([]);
    setReasonVal('');
    setFormErr('');
    setModalOpen(true);
  }, []);

  useEffect(() => {
    if (newFlagTrigger > 0) openCreate();
  }, [newFlagTrigger, openCreate]);

  const openEdit = (f: FeatureFlag) => {
    setEditing(f);
    setKeyVal(f.key);
    setNameVal(f.name || f.key);
    setDescVal(f.description || '');
    setTypeVal(f.type);
    setHashAttr(f.hash_attribute || 'distinct_id');
    setIsKillSwitch(f.is_kill_switch);
    setVariantsVal(f.variants?.length ? [...f.variants] : []);
    setEnabledVal(Boolean(f.config?.enabled));
    setRolloutPct(Math.round((f.config?.rollout_bps ?? 10000) / 100));
    setDefaultVariant(f.config?.default_variant_key || f.variants?.[f.variants.length - 1]?.key || 'true');
    setOffVariant(f.config?.off_variant_key || f.variants?.[0]?.key || 'false');
    setRulesVal(f.config?.rules ? JSON.parse(JSON.stringify(f.config.rules)) : []);
    setOverridesVal(f.config?.overrides ? [...f.config.overrides] : []);
    setPrereqsVal(f.config?.prerequisites ? [...f.config.prerequisites] : []);
    setReasonVal('');
    setFormErr('');
    setModalOpen(true);
  };

  const handleTypeChange = (next: 'boolean' | 'string' | 'number' | 'json') => {
    setTypeVal(next);
    if (next === 'boolean') {
      setVariantsVal([
        { key: 'false', name: 'Off', value: false },
        { key: 'true', name: 'On', value: true },
      ]);
      setOffVariant('false');
      setDefaultVariant('true');
    } else if (next === 'string') {
      setVariantsVal([
        { key: 'control', name: 'Control', value: 'v1' },
        { key: 'treatment', name: 'Treatment', value: 'v2' },
      ]);
      setOffVariant('control');
      setDefaultVariant('treatment');
    } else if (next === 'number') {
      setVariantsVal([
        { key: 'control', name: 'Control', value: 0 },
        { key: 'treatment', name: 'Treatment', value: 1 },
      ]);
      setOffVariant('control');
      setDefaultVariant('treatment');
    } else {
      setVariantsVal([
        { key: 'control', name: 'Control', value: { enabled: false } },
        { key: 'treatment', name: 'Treatment', value: { enabled: true } },
      ]);
      setOffVariant('control');
      setDefaultVariant('treatment');
    }
  };

  const handleToggle = async (f: FeatureFlag, next: boolean) => {
    if (!currentProject || !envId || !f.config) return;
    setFlags((prev) => prev.map((x) => (x.id === f.id ? { ...x, config: { ...x.config!, enabled: next } } : x)));
    try {
      await api.updateFlagConfig(
        currentProject.id,
        f.id,
        envId,
        { ...f.config, enabled: next },
        next ? 'Enabled flag' : f.is_kill_switch ? 'KILL SWITCH activated' : 'Disabled flag'
      );
      await loadData();
    } catch {
      await loadData();
    }
  };

  const handleQuickRollout = async (f: FeatureFlag, pct: number) => {
    if (!currentProject || !envId || !f.config) return;
    await api.updateFlagConfig(
      currentProject.id,
      f.id,
      envId,
      { ...f.config, rollout_bps: pct * 100 },
      `Rollout updated to ${pct}%`
    );
    await loadData();
  };

  const handleSave = async (e: React.FormEvent) => {
    e.preventDefault();
    if (!currentProject || !envId) return;
    setSaving(true);
    setFormErr('');
    try {
      const cfg = {
        environment_id: envId,
        enabled: enabledVal,
        default_variant_key: defaultVariant,
        off_variant_key: offVariant,
        default_weights: editing?.config?.default_weights || {},
        rollout_bps: rolloutPct * 100,
        rules: rulesVal,
        overrides: overridesVal.filter((o) => o.value.trim() !== ''),
        prerequisites: prereqsVal.filter((p) => p.flag_key.trim() !== ''),
      };
      if (editing) {
        await api.updateFlagMeta(currentProject.id, editing.id, {
          name: nameVal.trim() || keyVal.trim(),
          description: descVal.trim(),
          hash_attribute: hashAttr.trim() || 'distinct_id',
          is_kill_switch: isKillSwitch,
          variants: variantsVal,
        });
        await api.updateFlagConfig(currentProject.id, editing.id, envId, cfg, reasonVal.trim() || 'Edited in dashboard');
      } else {
        await api.createFlag(currentProject.id, {
          key: keyVal.trim(),
          name: nameVal.trim() || keyVal.trim(),
          description: descVal.trim(),
          type: typeVal,
          hash_attribute: hashAttr.trim() || 'distinct_id',
          is_kill_switch: isKillSwitch,
          variants: variantsVal,
          config: cfg,
          reason: reasonVal.trim() || 'Created flag',
        });
      }
      setModalOpen(false);
      await loadData();
    } catch (err) {
      setFormErr(err instanceof Error ? err.message : 'Failed to save flag');
    } finally {
      setSaving(false);
    }
  };

  const openHistory = async (f: FeatureFlag) => {
    if (!currentProject || !envId) return;
    setHistFlag(f);
    const res = await api.listFlagRevisions(currentProject.id, f.id, envId);
    setRevisions(res.revisions || []);
  };

  const handleRollback = async (version: number) => {
    if (!currentProject || !envId || !histFlag) return;
    await api.rollbackFlag(currentProject.id, histFlag.id, envId, version);
    setHistFlag(null);
    await loadData();
  };

  const handleCopyFrom = async (f: FeatureFlag, fromEnvId: string) => {
    if (!currentProject || !envId) return;
    await api.copyFlagConfig(currentProject.id, f.id, fromEnvId, envId);
    await loadData();
  };

  const handleDelete = async (f: FeatureFlag) => {
    if (!currentProject) return;
    if (!window.confirm(`Delete feature flag "${f.key}" across all environments?`)) return;
    await api.deleteFlag(currentProject.id, f.id);
    await loadData();
  };

  const handleCreateSegment = async (e: React.FormEvent) => {
    e.preventDefault();
    if (!currentProject || !segKey.trim()) return;
    const conds: FlagCondition[] = segCondVal.trim()
      ? [{ property: segCondProp.trim(), operator: segCondOp, value: segCondVal.trim() }]
      : [];
    await api.createSegment(currentProject.id, {
      key: segKey.trim(),
      name: segName.trim() || segKey.trim(),
      conditions: conds,
      included_ids: segInc
        .split(',')
        .map((s) => s.trim())
        .filter(Boolean),
    });
    setSegKey('');
    setSegName('');
    setSegInc('');
    setSegCondVal('');
    await loadData();
  };

  const runPlayground = async () => {
    if (!currentProject || !envId) return;
    let parsed: Record<string, unknown> = {};
    try {
      parsed = JSON.parse(pgProps || '{}');
    } catch {
      parsed = {};
    }
    const res = await api.playground(currentProject.id, {
      environment_id: envId,
      flag_key: pgFlagKey || undefined,
      distinct_id: pgUser.trim() || 'anon',
      properties: parsed,
    });
    setPgResult(res.result || null);
    setPgAll(res.results || null);
  };

  const copyText = async (label: string, text: string) => {
    await navigator.clipboard.writeText(text).catch(() => {});
    setCopiedKey(label);
    setTimeout(() => setCopiedKey(''), 1500);
  };

  const activeEnv = envs.find((e) => e.id === envId);
  if (!currentProject) return null;

  return (
    <div className="space-y-5">
      {/* Header + Environment Switcher */}
      <div className="flex flex-wrap items-end justify-between gap-3">
        <div>
          <h1 className="text-xl font-normal tracking-tight text-foreground">Feature Flags</h1>
          <p className="mt-0.5 text-xs text-muted">
            Environments, kill switches, multivariate payloads, SSE streaming (&lt;100ms), audit rollback &amp; debugger.
          </p>
        </div>
        <div className="flex flex-wrap items-center gap-2">
          <div className="seg-group">
            {envs.map((env) => (
              <button
                key={env.id}
                type="button"
                onClick={() => setEnvId(env.id)}
                className={`seg-pill font-mono ${env.id === envId ? 'seg-pill-active' : 'seg-pill-idle'}`}
              >
                {env.key}
              </button>
            ))}
          </div>
          <Button size="sm" onClick={openCreate}>
            <Plus className="h-3.5 w-3.5" />
            New flag
          </Button>
        </div>
      </div>

      {/* Sub-navigation Segmented Pills */}
      <div className="seg-group">
        {[
          { id: 'flags', label: `Flags (${flags.length})`, icon: Flag },
          { id: 'segments', label: `Segments (${segments.length})`, icon: Layers },
          { id: 'playground', label: 'Playground', icon: Play },
          { id: 'sdks', label: 'SDK & SSE', icon: Code2 },
        ].map((t) => (
          <button
            key={t.id}
            type="button"
            onClick={() => setTab(t.id as typeof tab)}
            className={`seg-pill ${tab === t.id ? 'seg-pill-active' : 'seg-pill-idle'}`}
          >
            <t.icon className="h-3.5 w-3.5" />
            {t.label}
          </button>
        ))}
      </div>

      {/* Env API Keys Strip */}
      {activeEnv && tab === 'flags' && (
        <div className="flex flex-wrap items-center justify-between gap-2 rounded-md border border-border bg-surface px-3 py-2 text-[11px]">
          <div className="flex flex-wrap items-center gap-3 font-mono text-muted">
            <span>
              <strong className="text-foreground">{activeEnv.name}</strong> keys:
            </span>
            <button
              type="button"
              onClick={() => copyText('pk', activeEnv.public_write_key)}
              className="flex items-center gap-1 rounded bg-background px-2 py-0.5 hover:text-foreground"
            >
              pk: {activeEnv.public_write_key.slice(0, 14)}...
              {copiedKey === 'pk' ? <Check className="h-3 w-3 text-positive" /> : <Copy className="h-3 w-3" />}
            </button>
            <button
              type="button"
              onClick={() => copyText('sk', activeEnv.secret_api_key)}
              className="flex items-center gap-1 rounded bg-background px-2 py-0.5 hover:text-foreground"
            >
              sk (SSE/local): {activeEnv.secret_api_key.slice(0, 14)}...
              {copiedKey === 'sk' ? <Check className="h-3 w-3 text-positive" /> : <Copy className="h-3 w-3" />}
            </button>
          </div>
          <span className="font-mono text-[10px] text-positive">● SSE ready (/ingest/flags/stream)</span>
        </div>
      )}

      {/* TAB: FLAGS */}
      {tab === 'flags' && (
        <>
          {flags.length === 0 ? (
            <Card className="p-10 text-center">
              <Flag className="mx-auto h-7 w-7 text-subtle" />
              <h2 className="mt-3 text-sm font-medium text-foreground">No feature flags yet</h2>
              <p className="mx-auto mt-1 max-w-md text-xs text-muted">
                Create boolean kill switches, multivariate string/JSON configs, or flags linked to A/B experiments.
              </p>
              <Button size="sm" className="mt-4" onClick={openCreate}>
                <Plus className="h-3.5 w-3.5" /> Create Flag
              </Button>
            </Card>
          ) : (
            <div className="space-y-3">
              {flags.map((f) => {
                const cfg = f.config;
                const enabled = Boolean(cfg?.enabled);
                const pct = Math.round((cfg?.rollout_bps ?? 0) / 100);
                return (
                  <Card key={f.id} className="p-4">
                    <div className="flex flex-wrap items-start justify-between gap-4">
                      <div className="min-w-0 flex-1 space-y-2">
                        <div className="flex flex-wrap items-center gap-2">
                          <code className="font-mono text-xs font-semibold text-foreground">{f.key}</code>
                          <Badge variant={enabled ? 'positive' : 'default'}>{enabled ? 'ON' : 'OFF'}</Badge>
                          <Badge variant="primary" className="font-mono">{f.type}</Badge>
                          {f.is_kill_switch && (
                            <Badge variant="negative" className="gap-1">
                              <ShieldAlert className="h-3 w-3" /> kill switch
                            </Badge>
                          )}
                          {f.is_stale && (
                            <Badge variant="default" className="gap-1 text-amber-400">
                              <AlertTriangle className="h-3 w-3" /> stale
                            </Badge>
                          )}
                          <span className="font-mono text-[10px] text-subtle">
                            v{cfg?.version ?? 1} · {f.eval_count_7d} evals/7d · hash:{f.hash_attribute}
                          </span>
                        </div>
                        {f.description && <p className="text-xs text-muted">{f.description}</p>}

                        {/* Variants preview */}
                        <div className="flex flex-wrap items-center gap-1.5">
                          {(f.variants || []).map((v) => (
                            <span key={v.key} className="rounded border border-border bg-background px-2 py-0.5 font-mono text-[10px] text-muted">
                              {v.key}: <span className="text-foreground">{JSON.stringify(v.value)}</span>
                              {cfg?.default_weights?.[v.key] ? ` (${(cfg.default_weights[v.key] / 100).toFixed(1)}%)` : ''}
                            </span>
                          ))}
                          {(cfg?.prerequisites?.length || 0) > 0 && (
                            <span className="rounded border border-border bg-background px-2 py-0.5 font-mono text-[10px] text-amber-400">
                              {cfg!.prerequisites.length} prereq
                            </span>
                          )}
                          {(cfg?.overrides?.length || 0) > 0 && (
                            <span className="rounded border border-border bg-background px-2 py-0.5 font-mono text-[10px] text-primary">
                              {cfg!.overrides.length} override
                            </span>
                          )}
                          {(cfg?.rules?.length || 0) > 0 && (
                            <span className="rounded border border-border bg-background px-2 py-0.5 font-mono text-[10px] text-muted">
                              {cfg!.rules.length} rule(s)
                            </span>
                          )}
                        </div>

                        {/* Quick Rollout Slider */}
                        <div className="flex max-w-xs items-center gap-3 pt-1">
                          <span className="text-[11px] text-subtle">Rollout</span>
                          <Slider
                            value={[pct]}
                            min={0}
                            max={100}
                            step={5}
                            onValueChange={([v]) =>
                              setFlags((prev) =>
                                prev.map((x) => (x.id === f.id && x.config ? { ...x, config: { ...x.config, rollout_bps: v * 100 } } : x))
                              )
                            }
                            onValueCommit={([v]) => handleQuickRollout(f, v)}
                          />
                          <span className="w-10 text-right font-mono text-[11px] text-foreground tabular-nums">{pct}%</span>
                        </div>
                      </div>

                      <div className="flex items-center gap-1.5">
                        {envs.filter((e) => e.id !== envId).length > 0 && (
                          <select
                            defaultValue=""
                            onChange={(e) => {
                              if (e.target.value) {
                                handleCopyFrom(f, e.target.value);
                                e.target.value = '';
                              }
                            }}
                            className="h-7 rounded border border-border bg-background px-1.5 text-[10px] text-muted"
                          >
                            <option value="">Copy from...</option>
                            {envs
                              .filter((e) => e.id !== envId)
                              .map((e) => (
                                <option key={e.id} value={e.id}>
                                  {e.key}
                                </option>
                              ))}
                          </select>
                        )}
                        <Button variant="ghost" size="icon" onClick={() => openHistory(f)} title="Audit history & rollback">
                          <History className="h-3.5 w-3.5" />
                        </Button>
                        <Button variant="ghost" size="icon" onClick={() => openEdit(f)} title="Edit flag">
                          <Pencil className="h-3.5 w-3.5" />
                        </Button>
                        <Button variant="ghost" size="icon" onClick={() => handleDelete(f)} title="Delete flag">
                          <Trash2 className="h-3.5 w-3.5 text-muted hover:text-negative" />
                        </Button>
                        <Switch checked={enabled} onCheckedChange={(c) => handleToggle(f, c)} />
                      </div>
                    </div>
                  </Card>
                );
              })}
            </div>
          )}
        </>
      )}

      {/* TAB: SEGMENTS */}
      {tab === 'segments' && (
        <div className="grid gap-4 lg:grid-cols-2">
          <Card className="p-4 space-y-3">
            <h2 className="text-xs font-semibold text-foreground">Create Reusable Segment</h2>
            <form onSubmit={handleCreateSegment} className="space-y-2.5">
              <div className="grid gap-2 sm:grid-cols-2">
                <Input value={segKey} onChange={(e) => setSegKey(e.target.value)} placeholder="internal_team" className="font-mono" required />
                <Input value={segName} onChange={(e) => setSegName(e.target.value)} placeholder="Internal Team" />
              </div>
              <Input value={segInc} onChange={(e) => setSegInc(e.target.value)} placeholder="Included distinct_ids (comma-separated)" />
              <div className="grid gap-2 sm:grid-cols-3">
                <Input value={segCondProp} onChange={(e) => setSegCondProp(e.target.value)} placeholder="email" className="font-mono" />
                <select value={segCondOp} onChange={(e) => setSegCondOp(e.target.value)} className="h-8 rounded-md border border-border bg-surface px-2 font-mono text-xs">
                  {OPERATORS.slice(0, 12).map((op) => (
                    <option key={op} value={op}>{op}</option>
                  ))}
                </select>
                <Input value={segCondVal} onChange={(e) => setSegCondVal(e.target.value)} placeholder="@acme.io" className="font-mono" />
              </div>
              <Button type="submit" size="sm">Create Segment</Button>
            </form>
          </Card>

          <Card className="p-4 space-y-2">
            <h2 className="text-xs font-semibold text-foreground">Active Segments</h2>
            {segments.length === 0 ? (
              <p className="text-xs text-muted">No segments yet. Reuse segments across multiple flags via <code className="font-mono">in_segment</code>.</p>
            ) : (
              segments.map((s) => (
                <div key={s.id} className="flex items-center justify-between rounded-md border border-border bg-background p-2.5 text-xs">
                  <div>
                    <code className="font-mono font-semibold text-foreground">{s.key}</code>
                    <p className="text-[11px] text-muted">
                      {s.included_ids?.length || 0} IDs · {s.conditions?.length || 0} rule(s)
                    </p>
                  </div>
                  <Button
                    variant="ghost"
                    size="icon"
                    onClick={async () => {
                      await api.deleteSegment(currentProject.id, s.id);
                      loadData();
                    }}
                  >
                    <Trash2 className="h-3.5 w-3.5 text-muted hover:text-negative" />
                  </Button>
                </div>
              ))
            )}
          </Card>
        </div>
      )}

      {/* TAB: PLAYGROUND / DEBUGGER */}
      {tab === 'playground' && (
        <div className="grid gap-4 lg:grid-cols-2">
          <Card className="p-4 space-y-3">
            <h2 className="text-xs font-semibold text-foreground">Evaluation Playground ({activeEnv?.key})</h2>
            <div className="space-y-2">
              <label className="text-[11px] text-muted">Flag (leave blank to evaluate all)</label>
              <select value={pgFlagKey} onChange={(e) => setPgFlagKey(e.target.value)} className="h-8 w-full rounded-md border border-border bg-background px-2 font-mono text-xs">
                <option value="">All flags</option>
                {flags.map((f) => (
                  <option key={f.id} value={f.key}>{f.key}</option>
                ))}
              </select>
            </div>
            <div className="space-y-1">
              <label className="text-[11px] text-muted">distinct_id</label>
              <Input value={pgUser} onChange={(e) => setPgUser(e.target.value)} className="font-mono" />
            </div>
            <div className="space-y-1">
              <label className="text-[11px] text-muted">Properties JSON (merged with stored person traits)</label>
              <textarea
                value={pgProps}
                onChange={(e) => setPgProps(e.target.value)}
                rows={5}
                className="w-full rounded-md border border-border bg-background p-2 font-mono text-xs text-foreground"
              />
            </div>
            <Button size="sm" onClick={runPlayground}>
              <Play className="h-3.5 w-3.5" /> Evaluate
            </Button>
          </Card>

          <Card className="p-4 space-y-3">
            <h2 className="text-xs font-semibold text-foreground">Trace Result</h2>
            {pgResult ? (
              <div className="space-y-2.5 text-xs">
                <div className="flex flex-wrap gap-2">
                  <Badge variant={pgResult.enabled ? 'positive' : 'default'}>{pgResult.variant}</Badge>
                  <Badge variant="primary">{pgResult.reason}</Badge>
                  <span className="font-mono text-[11px] text-muted">
                    bucket {pgResult.bucket_bps}/10000 ({(pgResult.bucket_bps / 100).toFixed(2)}%)
                  </span>
                </div>
                <pre className="rounded bg-background p-2 font-mono text-[11px] text-foreground">
                  {JSON.stringify({ value: pgResult.value, payload: pgResult.payload, hash: `${pgResult.hash_attribute}=${pgResult.hash_value}` }, null, 2)}
                </pre>
                <div className="space-y-1">
                  {(pgResult.trace || []).map((t, i) => (
                    <div key={i} className="flex items-start gap-2 rounded border border-border bg-background px-2.5 py-1.5 text-[11px]">
                      <span className={t.matched ? 'text-positive' : 'text-subtle'}>{t.matched ? '✓' : '·'}</span>
                      <span className="font-mono text-muted">{t.stage}:</span>
                      <span className="text-foreground">{t.detail}</span>
                    </div>
                  ))}
                </div>
              </div>
            ) : pgAll ? (
              <div className="space-y-1.5 max-h-96 overflow-y-auto">
                {Object.values(pgAll).map((r) => (
                  <div key={r.flag_key} className="flex items-center justify-between rounded border border-border bg-background px-2.5 py-1.5 text-xs font-mono">
                    <span>{r.flag_key}</span>
                    <div className="flex items-center gap-2">
                      <span className="text-[10px] text-subtle">{r.reason}</span>
                      <Badge variant={r.enabled ? 'positive' : 'default'}>{r.variant}</Badge>
                    </div>
                  </div>
                ))}
              </div>
            ) : (
              <p className="text-xs text-muted">Run an evaluation to inspect FNV-1a bucket, matched rule, and variant payload.</p>
            )}
          </Card>
        </div>
      )}

      {/* TAB: SDK & SSE */}
      {tab === 'sdks' && activeEnv && (
        <div className="grid gap-4 lg:grid-cols-2">
          <Card className="p-4 space-y-2">
            <h3 className="text-xs font-semibold text-foreground">Node / TypeScript (Local Eval + SSE)</h3>
            <pre className="overflow-x-auto rounded bg-background p-3 font-mono text-[11px] text-muted">
{`import { Traction } from 'traction';

const traction = new Traction({
  apiKey: '${activeEnv.secret_api_key}',
  host: '${window.location.origin}',
  enableLocalEvaluation: true, // SSE push + ETag polling
});

const res = traction.getFeatureFlagLocal('${flags[0]?.key || 'my-flag'}', 'usr_123', {
  plan: 'pro',
});
console.log(res.variant, res.value, res.payload);`}
            </pre>
          </Card>
          <Card className="p-4 space-y-2">
            <h3 className="text-xs font-semibold text-foreground">Go Backend SDK (Zero-Deps + SSE)</h3>
            <pre className="overflow-x-auto rounded bg-background p-3 font-mono text-[11px] text-muted">
{`client := traction.New(traction.Config{
    APIKey: "${activeEnv.secret_api_key}",
    Host:   "${window.location.origin}",
    EnableLocalEvaluation: true,
})
defer client.Shutdown()

if client.IsFeatureEnabled("${flags[0]?.key || 'my-flag'}", "org_42", props, false) {
    // Runs in ~1us locally, updates via SSE in <100ms
}`}
            </pre>
          </Card>
        </div>
      )}

      {/* EDIT / CREATE FLAG DIALOG */}
      <Dialog open={modalOpen} onOpenChange={setModalOpen}>
        <DialogContent className="max-w-2xl max-h-[90vh] overflow-y-auto">
          <DialogHeader>
            <DialogTitle>{editing ? `Edit Flag: ${editing.key}` : 'Create Feature Flag'}</DialogTitle>
            <DialogDescription>Environment: {activeEnv?.name} ({activeEnv?.key}). Saved changes push over SSE immediately.</DialogDescription>
          </DialogHeader>
          <form onSubmit={handleSave} className="space-y-4">
            <div className="grid gap-3 sm:grid-cols-3">
              <div>
                <label className="text-[11px] text-muted">Key</label>
                <Input value={keyVal} onChange={(e) => setKeyVal(e.target.value)} disabled={Boolean(editing)} placeholder="new-deploy-ui" className="font-mono" required />
              </div>
              <div>
                <label className="text-[11px] text-muted">Type</label>
                <select value={typeVal} disabled={Boolean(editing)} onChange={(e) => handleTypeChange(e.target.value as typeof typeVal)} className="h-8 w-full rounded-md border border-border bg-surface px-2 text-xs">
                  <option value="boolean">Boolean</option>
                  <option value="string">String (multivariate)</option>
                  <option value="number">Number</option>
                  <option value="json">JSON payload</option>
                </select>
              </div>
              <div>
                <label className="text-[11px] text-muted">Hash Attribute</label>
                <Input value={hashAttr} onChange={(e) => setHashAttr(e.target.value)} placeholder="distinct_id / org_id" className="font-mono" />
              </div>
            </div>
            <div className="grid gap-3 sm:grid-cols-2">
              <Input value={nameVal} onChange={(e) => setNameVal(e.target.value)} placeholder="Human-friendly name" />
              <Input value={descVal} onChange={(e) => setDescVal(e.target.value)} placeholder="Description / goal" />
            </div>
            <div className="flex flex-wrap items-center gap-6 rounded-md border border-border bg-background p-3 text-xs">
              <label className="flex items-center gap-2">
                <Switch checked={enabledVal} onCheckedChange={setEnabledVal} /> Enabled in {activeEnv?.key}
              </label>
              <label className="flex items-center gap-2">
                <Switch checked={isKillSwitch} onCheckedChange={setIsKillSwitch} /> Mark as Kill Switch
              </label>
            </div>

            {/* Rollout */}
            <div className="space-y-2 rounded-md border border-border bg-background p-3">
              <div className="flex items-center justify-between text-xs">
                <span className="font-medium text-muted">Default Rollout (10,000 buckets FNV-1a)</span>
                <span className="font-mono font-semibold text-primary">{rolloutPct}%</span>
              </div>
              <Slider value={[rolloutPct]} min={0} max={100} step={1} onValueChange={([v]) => setRolloutPct(v)} />
              <div className="grid gap-2 sm:grid-cols-2 pt-1">
                <div>
                  <label className="text-[10px] text-subtle">Default ON Variant</label>
                  <select value={defaultVariant} onChange={(e) => setDefaultVariant(e.target.value)} className="h-8 w-full rounded border border-border bg-surface px-2 font-mono text-xs">
                    {variantsVal.map((v) => <option key={v.key} value={v.key}>{v.key}</option>)}
                  </select>
                </div>
                <div>
                  <label className="text-[10px] text-subtle">OFF / Fallback Variant</label>
                  <select value={offVariant} onChange={(e) => setOffVariant(e.target.value)} className="h-8 w-full rounded border border-border bg-surface px-2 font-mono text-xs">
                    {variantsVal.map((v) => <option key={v.key} value={v.key}>{v.key}</option>)}
                  </select>
                </div>
              </div>
            </div>

            {/* Overrides */}
            <div className="space-y-2">
              <div className="flex items-center justify-between">
                <span className="text-xs font-medium text-muted">Individual Overrides</span>
                <Button type="button" variant="secondary" size="sm" onClick={() => setOverridesVal((p) => [...p, { attribute: 'distinct_id', value: '', variant_key: defaultVariant }])}>
                  <Plus className="h-3 w-3" /> Add Override
                </Button>
              </div>
              {overridesVal.map((ov, i) => (
                <div key={i} className="flex items-center gap-2">
                  <Input value={ov.attribute} onChange={(e) => setOverridesVal((p) => p.map((x, j) => (j === i ? { ...x, attribute: e.target.value } : x)))} placeholder="email" className="font-mono w-32" />
                  <Input value={ov.value} onChange={(e) => setOverridesVal((p) => p.map((x, j) => (j === i ? { ...x, value: e.target.value } : x)))} placeholder="vip@acme.io" className="font-mono" />
                  <select value={ov.variant_key} onChange={(e) => setOverridesVal((p) => p.map((x, j) => (j === i ? { ...x, variant_key: e.target.value } : x)))} className="h-8 rounded border border-border bg-surface px-2 font-mono text-xs">
                    {variantsVal.map((v) => <option key={v.key} value={v.key}>{v.key}</option>)}
                  </select>
                  <Button type="button" variant="ghost" size="icon" onClick={() => setOverridesVal((p) => p.filter((_, j) => j !== i))}><Trash2 className="h-3.5 w-3.5" /></Button>
                </div>
              ))}
            </div>

            {/* Targeting Rules */}
            <div className="space-y-2">
              <div className="flex items-center justify-between">
                <span className="text-xs font-medium text-muted">Targeting Rules</span>
                <Button
                  type="button"
                  variant="secondary"
                  size="sm"
                  onClick={() => setRulesVal((p) => [...p, { description: 'Rule', conditions: [{ property: 'plan', operator: 'equals', value: 'pro' }], variant_key: defaultVariant, rollout_bps: 10000 }])}
                >
                  <Plus className="h-3 w-3" /> Add Rule
                </Button>
              </div>
              {rulesVal.map((r, rIdx) => (
                <div key={rIdx} className="space-y-2 rounded border border-border bg-background p-2.5">
                  <div className="flex items-center gap-2">
                    <Input value={r.description || ''} onChange={(e) => setRulesVal((p) => p.map((x, j) => (j === rIdx ? { ...x, description: e.target.value } : x)))} placeholder="Rule label" className="text-xs" />
                    <select value={r.variant_key || defaultVariant} onChange={(e) => setRulesVal((p) => p.map((x, j) => (j === rIdx ? { ...x, variant_key: e.target.value } : x)))} className="h-8 rounded border border-border bg-surface px-2 font-mono text-xs">
                      {variantsVal.map((v) => <option key={v.key} value={v.key}>→ {v.key}</option>)}
                    </select>
                    <Button type="button" variant="ghost" size="icon" onClick={() => setRulesVal((p) => p.filter((_, j) => j !== rIdx))}><Trash2 className="h-3.5 w-3.5" /></Button>
                  </div>
                  {(r.conditions || []).map((c, cIdx) => (
                    <div key={cIdx} className="flex items-center gap-2">
                      <select
                        aria-label="Whose property"
                        value={c.source || ''}
                        onChange={(e) => setCondition(rIdx, cIdx, { source: e.target.value || undefined })}
                        className="h-8 rounded border border-border bg-surface px-2 font-mono text-xs"
                      >
                        <option value="">person</option>
                        {sourcesFor(c.source).map((s) => <option key={s} value={s}>{s}</option>)}
                      </select>
                      <Input value={c.property} onChange={(e) => setRulesVal((p) => p.map((x, j) => (j === rIdx ? { ...x, conditions: x.conditions.map((cc, k) => (k === cIdx ? { ...cc, property: e.target.value } : cc)) } : x)))} placeholder="property" className="font-mono" />
                      <select value={c.operator} onChange={(e) => setRulesVal((p) => p.map((x, j) => (j === rIdx ? { ...x, conditions: x.conditions.map((cc, k) => (k === cIdx ? { ...cc, operator: e.target.value } : cc)) } : x)))} className="h-8 rounded border border-border bg-surface px-2 font-mono text-xs">
                        {OPERATORS.map((op) => <option key={op} value={op}>{op}</option>)}
                      </select>
                      <Input value={String(c.value ?? '')} onChange={(e) => setRulesVal((p) => p.map((x, j) => (j === rIdx ? { ...x, conditions: x.conditions.map((cc, k) => (k === cIdx ? { ...cc, value: e.target.value } : cc)) } : x)))} placeholder="value" className="font-mono" />
                      <Button
                        type="button"
                        variant="ghost"
                        size="icon"
                        aria-label="Remove condition"
                        disabled={(r.conditions || []).length <= 1}
                        onClick={() => setRulesVal((p) => p.map((x, j) => (j === rIdx ? { ...x, conditions: x.conditions.filter((_, k) => k !== cIdx) } : x)))}
                      >
                        <Trash2 className="h-3.5 w-3.5" />
                      </Button>
                    </div>
                  ))}
                  <Button
                    type="button"
                    variant="ghost"
                    size="sm"
                    onClick={() => setRulesVal((p) => p.map((x, j) => (j === rIdx ? { ...x, conditions: [...(x.conditions || []), { property: '', operator: 'equals', value: '' }] } : x)))}
                  >
                    <Plus className="h-3 w-3" /> And condition
                  </Button>
                </div>
              ))}
            </div>

            <Input value={reasonVal} onChange={(e) => setReasonVal(e.target.value)} placeholder="Audit log reason (optional, e.g. 'Ramp beta to 25%')" />
            {formErr && <p className="text-xs text-negative">{formErr}</p>}
            <div className="flex justify-end gap-2">
              <Button type="button" variant="outline" onClick={() => setModalOpen(false)}>Cancel</Button>
              <Button type="submit" disabled={saving}>{saving ? 'Saving...' : 'Save Flag'}</Button>
            </div>
          </form>
        </DialogContent>
      </Dialog>

      {/* AUDIT HISTORY / ROLLBACK DIALOG */}
      <Dialog open={Boolean(histFlag)} onOpenChange={(o) => !o && setHistFlag(null)}>
        <DialogContent className="max-w-lg max-h-[85vh] overflow-y-auto">
          <DialogHeader>
            <DialogTitle>Audit History: {histFlag?.key}</DialogTitle>
            <DialogDescription>Every change is versioned. Roll back instantly with 1 click.</DialogDescription>
          </DialogHeader>
          <div className="space-y-2">
            {revisions.map((rev) => (
              <div key={rev.id} className="rounded border border-border bg-background p-3 text-xs space-y-1.5">
                <div className="flex items-center justify-between">
                  <div className="flex items-center gap-2">
                    <Badge variant="primary" className="font-mono">v{rev.version}</Badge>
                    <span className="text-foreground">{rev.reason}</span>
                  </div>
                  <Button variant="secondary" size="sm" onClick={() => handleRollback(rev.version)}>
                    <RotateCcw className="h-3 w-3" /> Rollback
                  </Button>
                </div>
                <p className="text-[10px] text-subtle">
                  {rev.actor_email || rev.actor_id || 'system'} · {new Date(rev.created_at).toLocaleString()}
                </p>
              </div>
            ))}
          </div>
        </DialogContent>
      </Dialog>
    </div>
  );
}
