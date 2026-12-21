import { useCallback, useEffect, useState } from 'react';
import { Check, Code2, Copy, Flag, Pencil, Plus, Trash2 } from 'lucide-react';
import { api, type FeatureFlag, type FlagRule } from '@/lib/api';
import { useApp } from '@/context/AppContext';
import { Button } from '@/components/ui/button';
import { Input } from '@/components/ui/input';
import { Switch } from '@/components/ui/switch';
import { Slider } from '@/components/ui/slider';
import { Badge, Card } from '@/components/ui/badge';
import { Dialog, DialogContent, DialogDescription, DialogHeader, DialogTitle } from '@/components/ui/dialog';

export function FlagsPage() {
  const { currentProject, newFlagTrigger } = useApp();
  const [flags, setFlags] = useState<FeatureFlag[]>([]);
  const [loading, setLoading] = useState(true);
  const [copiedKey, setCopiedKey] = useState('');

  // Modal state
  const [modalOpen, setModalOpen] = useState(false);
  const [editing, setEditing] = useState<FeatureFlag | null>(null);
  const [keyVal, setKeyVal] = useState('');
  const [descVal, setDescVal] = useState('');
  const [enabledVal, setEnabledVal] = useState(true);
  const [rolloutVal, setRolloutVal] = useState(100);
  const [rulesVal, setRulesVal] = useState<FlagRule[]>([]);
  const [saving, setSaving] = useState(false);
  const [error, setError] = useState('');

  const load = useCallback(async () => {
    if (!currentProject) return;
    setLoading(true);
    try {
      const res = await api.listFlags(currentProject.id);
      setFlags(res.flags || []);
    } finally {
      setLoading(false);
    }
  }, [currentProject]);

  useEffect(() => {
    load();
  }, [load]);

  const openCreate = useCallback(() => {
    setEditing(null);
    setKeyVal('');
    setDescVal('');
    setEnabledVal(true);
    setRolloutVal(100);
    setRulesVal([]);
    setError('');
    setModalOpen(true);
  }, []);

  useEffect(() => {
    if (newFlagTrigger > 0) {
      openCreate();
    }
  }, [newFlagTrigger, openCreate]);

  const openEdit = (f: FeatureFlag) => {
    setEditing(f);
    setKeyVal(f.key);
    setDescVal(f.description || '');
    setEnabledVal(f.enabled);
    setRolloutVal(f.rollout_percentage);
    setRulesVal(f.rules ? [...f.rules] : []);
    setError('');
    setModalOpen(true);
  };

  const handleToggle = async (f: FeatureFlag, next: boolean) => {
    if (!currentProject) return;
    setFlags((prev) => prev.map((x) => (x.id === f.id ? { ...x, enabled: next } : x)));
    try {
      await api.updateFlag(currentProject.id, f.id, { enabled: next });
    } catch {
      load();
    }
  };

  const handleQuickRollout = async (f: FeatureFlag, pct: number) => {
    if (!currentProject) return;
    setFlags((prev) =>
      prev.map((x) => (x.id === f.id ? { ...x, rollout_percentage: pct } : x))
    );
    try {
      await api.updateFlag(currentProject.id, f.id, { rollout_percentage: pct });
    } catch {
      load();
    }
  };

  const handleSave = async (e: React.FormEvent) => {
    e.preventDefault();
    if (!currentProject) return;
    setSaving(true);
    setError('');
    try {
      const cleanedRules = rulesVal.filter((r) => r.property.trim() !== '');
      if (editing) {
        await api.updateFlag(currentProject.id, editing.id, {
          key: keyVal.trim(),
          description: descVal.trim(),
          enabled: enabledVal,
          rollout_percentage: rolloutVal,
          rules: cleanedRules,
        });
      } else {
        await api.createFlag(currentProject.id, {
          key: keyVal.trim(),
          description: descVal.trim(),
          enabled: enabledVal,
          rollout_percentage: rolloutVal,
          rules: cleanedRules,
        });
      }
      setModalOpen(false);
      await load();
    } catch (err) {
      setError(err instanceof Error ? err.message : 'Failed to save feature flag');
    } finally {
      setSaving(false);
    }
  };

  const handleDelete = async (f: FeatureFlag) => {
    if (!currentProject) return;
    if (!window.confirm(`Delete feature flag "${f.key}"?`)) return;
    await api.deleteFlag(currentProject.id, f.id);
    await load();
  };

  const copySnippet = async (flagKey: string) => {
    const code = `if (window.traction.isFeatureEnabled('${flagKey}')) {\n  // Feature enabled\n}`;
    await navigator.clipboard.writeText(code).catch(() => {});
    setCopiedKey(flagKey);
    setTimeout(() => setCopiedKey(''), 1800);
  };

  const addRule = () => {
    setRulesVal((prev) => [...prev, { property: 'email', operator: 'ends_with', value: '@company.com' }]);
  };

  const updateRule = (idx: number, patch: Partial<FlagRule>) => {
    setRulesVal((prev) => prev.map((r, i) => (i === idx ? { ...r, ...patch } : r)));
  };

  const removeRule = (idx: number) => {
    setRulesVal((prev) => prev.filter((_, i) => i !== idx));
  };

  if (!currentProject) return null;

  return (
    <div className="space-y-5">
      <div className="flex flex-wrap items-center justify-between gap-3">
        <div>
          <h1 className="text-base font-semibold tracking-tight text-foreground">Feature Flags</h1>
          <p className="text-xs text-muted">
            Sub-millisecond cached evaluation with deterministic FNV-1a rollouts and user property rules.
          </p>
        </div>
        <Button size="sm" onClick={openCreate}>
          <Plus className="h-3.5 w-3.5" />
          New Feature Flag
        </Button>
      </div>

      {flags.length === 0 ? (
        <Card className="p-10 text-center">
          <Flag className="mx-auto h-7 w-7 text-subtle" />
          <h2 className="mt-3 text-sm font-medium text-foreground">No feature flags yet</h2>
          <p className="mx-auto mt-1 max-w-md text-xs text-muted">
            Create your first flag to ship safely with percentage rollouts and property targeting.
          </p>
          <Button size="sm" className="mt-4" onClick={openCreate}>
            <Plus className="h-3.5 w-3.5" />
            Create Feature Flag
          </Button>
        </Card>
      ) : (
        <div className="space-y-3">
          {flags.map((f) => (
            <Card key={f.id} className="p-4">
              <div className="flex flex-wrap items-start justify-between gap-4">
                <div className="min-w-0 flex-1">
                  <div className="flex flex-wrap items-center gap-2">
                    <code className="font-mono text-xs font-semibold text-foreground">{f.key}</code>
                    <Badge variant={f.enabled ? 'positive' : 'default'}>
                      {f.enabled ? 'Active' : 'Off'}
                    </Badge>
                    <Badge variant="primary" className="font-mono tabular-nums">
                      {f.rollout_percentage}% rollout
                    </Badge>
                    {f.rules && f.rules.length > 0 && (
                      <Badge>{f.rules.length} rule{f.rules.length > 1 ? 's' : ''}</Badge>
                    )}
                  </div>
                  {f.description && (
                    <p className="mt-1 text-xs text-muted">{f.description}</p>
                  )}

                  {f.rules && f.rules.length > 0 && (
                    <div className="mt-2.5 flex flex-wrap gap-1.5">
                      {f.rules.map((r, i) => (
                        <span
                          key={i}
                          className="rounded border border-border bg-background px-2 py-0.5 font-mono text-[10px] text-muted"
                        >
                          <span className="text-foreground">{r.property}</span> {r.operator}{' '}
                          <span className="text-primary">&quot;{r.value}&quot;</span>
                        </span>
                      ))}
                    </div>
                  )}

                  {/* Inline Rollout Slider */}
                  <div className="mt-3 flex max-w-xs items-center gap-3">
                    <span className="text-[11px] text-subtle">Rollout</span>
                    <Slider
                      value={[f.rollout_percentage]}
                      min={0}
                      max={100}
                      step={5}
                      onValueChange={([v]) =>
                        setFlags((prev) =>
                          prev.map((x) => (x.id === f.id ? { ...x, rollout_percentage: v } : x))
                        )
                      }
                      onValueCommit={([v]) => handleQuickRollout(f, v)}
                    />
                    <span className="w-9 text-right font-mono text-[11px] text-foreground tabular-nums">
                      {f.rollout_percentage}%
                    </span>
                  </div>
                </div>

                <div className="flex items-center gap-2">
                  <Button
                    variant="secondary"
                    size="sm"
                    onClick={() => copySnippet(f.key)}
                    title="Copy JS SDK snippet"
                  >
                    {copiedKey === f.key ? (
                      <Check className="h-3.5 w-3.5 text-positive" />
                    ) : (
                      <Code2 className="h-3.5 w-3.5" />
                    )}
                    {copiedKey === f.key ? 'Copied' : 'SDK'}
                  </Button>
                  <Button variant="ghost" size="icon" onClick={() => openEdit(f)} title="Edit flag">
                    <Pencil className="h-3.5 w-3.5" />
                  </Button>
                  <Button
                    variant="ghost"
                    size="icon"
                    onClick={() => handleDelete(f)}
                    title="Delete flag"
                  >
                    <Trash2 className="h-3.5 w-3.5 text-muted hover:text-negative" />
                  </Button>
                  <Switch
                    checked={f.enabled}
                    onCheckedChange={(checked) => handleToggle(f, checked)}
                  />
                </div>
              </div>
            </Card>
          ))}
        </div>
      )}

      {/* SDK Reference Footer */}
      <Card className="p-4 bg-background">
        <div className="flex items-center justify-between">
          <span className="text-xs font-medium text-foreground">Client SDK Evaluation</span>
          <span className="font-mono text-[10px] text-subtle">POST /ingest/flags</span>
        </div>
        <pre className="mt-2 overflow-x-auto font-mono text-[11px] text-muted">
{`window.traction.identify('user_123', { email: 'dev@acme.io', plan: 'pro' });
if (window.traction.isFeatureEnabled('${flags[0]?.key || 'new-dashboard'}')) {
  // Deterministic rollout bucket matches
}`}
        </pre>
      </Card>

      {/* Create / Edit Flag Dialog */}
      <Dialog open={modalOpen} onOpenChange={setModalOpen}>
        <DialogContent className="max-w-xl">
          <DialogHeader>
            <DialogTitle>{editing ? 'Edit Feature Flag' : 'Create Feature Flag'}</DialogTitle>
            <DialogDescription>
              Flag changes invalidate the in-memory evaluation cache immediately.
            </DialogDescription>
          </DialogHeader>

          <form onSubmit={handleSave} className="space-y-4">
            <div className="grid gap-3 sm:grid-cols-2">
              <div className="space-y-1">
                <label className="text-xs font-medium text-muted">Flag Key</label>
                <Input
                  value={keyVal}
                  onChange={(e) => setKeyVal(e.target.value)}
                  placeholder="new-checkout-flow"
                  className="font-mono"
                  required
                  autoFocus
                />
              </div>
              <div className="space-y-1">
                <label className="text-xs font-medium text-muted">Status</label>
                <div className="flex h-8 items-center justify-between rounded-md border border-border bg-background px-3">
                  <span className="text-xs text-foreground">{enabledVal ? 'Enabled' : 'Disabled'}</span>
                  <Switch checked={enabledVal} onCheckedChange={setEnabledVal} />
                </div>
              </div>
            </div>

            <div className="space-y-1">
              <label className="text-xs font-medium text-muted">Description</label>
              <Input
                value={descVal}
                onChange={(e) => setDescVal(e.target.value)}
                placeholder="Gradual rollout of v2 checkout UI"
              />
            </div>

            <div className="space-y-2 rounded-md border border-border bg-background p-3">
              <div className="flex items-center justify-between text-xs">
                <span className="font-medium text-muted">Rollout Percentage</span>
                <span className="font-mono font-semibold text-primary tabular-nums">
                  {rolloutVal}%
                </span>
              </div>
              <Slider
                value={[rolloutVal]}
                min={0}
                max={100}
                step={1}
                onValueChange={([v]) => setRolloutVal(v)}
              />
              <p className="text-[11px] text-subtle">
                Deterministic FNV-1a bucket based on <code className="font-mono">flag_key + distinct_id</code>.
              </p>
            </div>

            <div className="space-y-2">
              <div className="flex items-center justify-between">
                <label className="text-xs font-medium text-muted">Property Targeting Rules</label>
                <Button type="button" variant="secondary" size="sm" onClick={addRule}>
                  <Plus className="h-3 w-3" />
                  Add Rule
                </Button>
              </div>
              {rulesVal.length === 0 ? (
                <p className="text-[11px] text-subtle">
                  No targeting rules — rollout applies to all users.
                </p>
              ) : (
                <div className="space-y-2">
                  {rulesVal.map((rule, idx) => (
                    <div key={idx} className="flex items-center gap-2">
                      <Input
                        value={rule.property}
                        onChange={(e) => updateRule(idx, { property: e.target.value })}
                        placeholder="email"
                        className="font-mono"
                      />
                      <select
                        value={rule.operator}
                        onChange={(e) =>
                          updateRule(idx, {
                            operator: e.target.value as FlagRule['operator'],
                          })
                        }
                        className="h-8 rounded-md border border-border bg-surface px-2 font-mono text-xs text-foreground"
                      >
                        <option value="equals">equals</option>
                        <option value="contains">contains</option>
                        <option value="ends_with">ends_with</option>
                      </select>
                      <Input
                        value={rule.value}
                        onChange={(e) => updateRule(idx, { value: e.target.value })}
                        placeholder="@acme.io"
                        className="font-mono"
                      />
                      <Button
                        type="button"
                        variant="ghost"
                        size="icon"
                        onClick={() => removeRule(idx)}
                      >
                        <Trash2 className="h-3.5 w-3.5 text-muted hover:text-negative" />
                      </Button>
                    </div>
                  ))}
                </div>
              )}
            </div>

            {error && <p className="text-xs text-negative">{error}</p>}

            <div className="flex justify-end gap-2 pt-2">
              <Button type="button" variant="outline" onClick={() => setModalOpen(false)}>
                Cancel
              </Button>
              <Button type="submit" disabled={saving}>
                {saving ? 'Saving...' : editing ? 'Save Changes' : 'Create Flag'}
              </Button>
            </div>
          </form>
        </DialogContent>
      </Dialog>

      {/* unused import guard */}
      <span className="hidden">
        <Copy />
        {loading}
      </span>
    </div>
  );
}
