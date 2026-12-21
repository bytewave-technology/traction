import { useMemo, useState } from 'react';
import { Link, useNavigate } from 'react-router-dom';
import { Archive, ArchiveRestore, ArrowDown, ArrowLeft, ArrowUp, Check, Copy, MoreHorizontal, Plus, Trash2, X } from 'lucide-react';
import { toast } from 'sonner';
import { api, type Environment, type EvalTraceResult, type FeatureFlag, type FlagConfig, type FlagRevision, type FlagRuleGroup, type FlagVariant } from '@/lib/api';
import { serverOrigin } from '@/lib/install';
import { useInvalidate, useProjectQuery } from '@/lib/query';
import { useProjectPath, useUrlState } from '@/lib/url';
import { cn, formatDate, formatDateTime, formatRelativeTime, plural } from '@/lib/utils';
import { useApp } from '@/context/AppContext';
import { CodeBlock } from '@/components/CodeBlock';
import { Badge, Card } from '@/components/ui/badge';
import { Button } from '@/components/ui/button';
import { useConfirm } from '@/components/ui/confirm';
import { CopyButton } from '@/components/ui/copy-button';
import { Field, Input, Select, Textarea } from '@/components/ui/input';
import { DropdownMenu, DropdownMenuContent, DropdownMenuItem, DropdownMenuLabel, DropdownMenuSeparator, DropdownMenuTrigger } from '@/components/ui/menu';
import { EmptyState, ErrorState, errorMessage, Segmented, SkeletonRows, Tabs } from '@/components/ui/page';
import { Slider } from '@/components/ui/slider';
import { Switch } from '@/components/ui/switch';
import { ConditionsEditor, newCondition, type RuleOptions } from './RuleEditor';
import { describeRule, EnvironmentPicker, percent, useEnvironment, useToggleFlag } from './shared';

export function FlagDetail({ flagKey }: { flagKey: string }) {
  const { currentProject } = useApp();
  const { env, envs, setEnv } = useEnvironment();
  const flags = useProjectQuery(['flags', env?.id ?? '', '1'], (pid) => api.listFlags(pid, env!.id, true), { enabled: Boolean(env) });
  const flag = flags.data?.flags.find((f) => f.key === flagKey);
  const [tab, setTab] = useUrlState<'targeting' | 'test' | 'code' | 'history'>('tab', 'targeting');
  const toggle = useToggleFlag(env);
  const invalidate = useInvalidate();
  const confirm = useConfirm();
  const navigate = useNavigate();
  const path = useProjectPath();

  if (flags.isError) return <Card><ErrorState error={flags.error} onRetry={flags.refetch} /></Card>;
  if (!flags.data || !env || !currentProject) return <Card><SkeletonRows /></Card>;
  if (!flag) {
    return <Card><EmptyState title={`There is no flag “${flagKey}”`} description="It may have been deleted." action={<Button asChild><Link to={path('flags')}>See all flags</Link></Button>} /></Card>;
  }

  const act = async (fn: () => Promise<unknown>, done: string) => {
    try {
      await fn();
      await invalidate('flags');
      toast.success(done);
      return true;
    } catch (e) {
      toast.error(errorMessage(e));
      return false;
    }
  };

  return (
    <>
      <Link to={path(`flags?env=${env.key}`)} className="mb-3 inline-flex items-center gap-1.5 text-sm text-muted hover:text-foreground">
        <ArrowLeft className="h-4 w-4" /> Feature flags
      </Link>
      <header className="mb-4 flex flex-wrap items-start justify-between gap-x-6 gap-y-3">
        <div className="min-w-0">
          <div className="flex min-w-0 items-center gap-1.5">
            <h1 className="truncate text-xl font-semibold">{flag.key}</h1>
            <CopyButton text={flag.key} label="Copy key" />
            {flag.archived_at && <Badge>Archived</Badge>}
            {flag.is_kill_switch && <Badge>Kill switch</Badge>}
          </div>
          {flag.description && <p className="mt-0.5 max-w-2xl text-sm text-muted">{flag.description}</p>}
        </div>
        <div className="flex flex-wrap items-center gap-2">
          <EnvironmentPicker env={env} envs={envs} onChange={setEnv} />
          <label className="flex h-9 cursor-pointer items-center gap-2.5 rounded-lg border border-border-strong px-3 text-sm font-medium">
            <Switch checked={Boolean(flag.config?.enabled)} disabled={Boolean(flag.archived_at)} onCheckedChange={(on) => void toggle(flag, on)} />
            {flag.config?.enabled ? 'On' : 'Off'}
          </label>
          <DropdownMenu>
            <DropdownMenuTrigger asChild>
              <Button variant="ghost" size="icon" title="More"><MoreHorizontal className="h-4 w-4" /></Button>
            </DropdownMenuTrigger>
            <DropdownMenuContent className="w-64">
              {envs.length > 1 && <DropdownMenuLabel>Copy settings into {env.name}</DropdownMenuLabel>}
              {envs.filter((e) => e.id !== env.id).map((e) => (
                <DropdownMenuItem
                  key={e.id}
                  onSelect={async () => {
                    if (await confirm({ title: `Copy from ${e.name}?`, description: `Who gets ${flag.key} in ${env.name} is replaced by its settings in ${e.name}. You can restore the old ones from History.`, action: 'Copy settings', destructive: false })) {
                      await act(() => api.copyFlagConfig(currentProject.id, flag.id, e.id, env.id), `Copied from ${e.name}`);
                    }
                  }}
                >
                  <Copy /> From {e.name}
                </DropdownMenuItem>
              ))}
              {envs.length > 1 && <DropdownMenuSeparator />}
              <DropdownMenuItem onSelect={() => void act(() => api.archiveFlag(currentProject.id, flag.id, !flag.archived_at), flag.archived_at ? 'Flag restored' : 'Flag archived')}>
                {flag.archived_at ? <><ArchiveRestore /> Restore</> : <><Archive /> Archive</>}
              </DropdownMenuItem>
              <DropdownMenuItem
                destructive
                onSelect={async () => {
                  if (!(await confirm({ title: `Delete ${flag.key}?`, description: 'It is deleted in every environment, with its history. Code that asks for it gets its default. This can’t be undone.', action: 'Delete flag' }))) return;
                  if (await act(() => api.deleteFlag(currentProject.id, flag.id), 'Flag deleted')) navigate(path('flags'));
                }}
              >
                <Trash2 /> Delete
              </DropdownMenuItem>
            </DropdownMenuContent>
          </DropdownMenu>
        </div>
      </header>

      <Tabs
        className="mb-5"
        value={tab}
        onChange={setTab}
        tabs={[{ value: 'targeting', label: 'Who gets it' }, { value: 'test', label: 'Try it' }, { value: 'code', label: 'Use in code' }, { value: 'history', label: 'History' }]}
      />
      {tab === 'targeting' && <Targeting key={`${env.id}:${flag.config?.version}:${flag.updated_at}`} flag={flag} env={env} others={flags.data.flags.filter((f) => f.id !== flag.id && !f.archived_at)} />}
      {tab === 'test' && <TryIt flag={flag} env={env} />}
      {tab === 'code' && <UseInCode flag={flag} env={env} />}
      {tab === 'history' && <History flag={flag} env={env} />}
    </>
  );
}

/** Numbers and JSON are typed as text, and turned back when saved. */
const toText = (v: unknown) => (typeof v === 'string' ? v : JSON.stringify(v));
function fromText(type: FeatureFlag['type'], text: string): unknown {
  if (type === 'number') {
    const n = Number(text);
    if (text.trim() === '' || Number.isNaN(n)) throw new Error(`“${text}” is not a number.`);
    return n;
  }
  if (type === 'json') {
    try {
      return JSON.parse(text);
    } catch {
      throw new Error(`“${text}” is not valid JSON.`);
    }
  }
  return text;
}

const localTime = (iso: string) => {
  const d = new Date(iso);
  return new Date(d.getTime() - d.getTimezoneOffset() * 60000).toISOString().slice(0, 16);
};

function Targeting({ flag, env, others }: { flag: FeatureFlag; env: Environment; others: FeatureFlag[] }) {
  const { currentProject } = useApp();
  const invalidate = useInvalidate();
  const boolean = flag.type === 'boolean';

  const initial = useMemo(() => {
    const c = flag.config;
    const config: FlagConfig = {
      environment_id: env.id,
      enabled: Boolean(c?.enabled),
      default_variant_key: c?.default_variant_key || flag.variants.at(-1)?.key || 'true',
      off_variant_key: c?.off_variant_key || flag.variants[0]?.key || 'false',
      default_weights: c?.default_weights ?? {},
      rollout_bps: c?.rollout_bps ?? 0,
      rules: c?.rules ?? [],
      overrides: c?.overrides ?? [],
      prerequisites: c?.prerequisites ?? [],
      schedule: c?.schedule ?? [],
    };
    return {
      config,
      variants: flag.variants.map((v) => ({ ...v, text: toText(v.value) })) as (FlagVariant & { text: string })[],
      name: flag.name,
      description: flag.description,
      hash: flag.hash_attribute || 'distinct_id',
      kill: flag.is_kill_switch,
    };
  }, [flag, env.id]);

  const [draft, setDraft] = useState(initial);
  const [reason, setReason] = useState('');
  const [error, setError] = useState('');
  const [saving, setSaving] = useState(false);
  const [more, setMore] = useState(initial.config.prerequisites.length > 0 || (initial.config.schedule ?? []).some((s) => !s.applied));

  const groups = useProjectQuery(['group-types'], (pid) => api.listGroupTypes(pid));
  const segments = useProjectQuery(['segments'], (pid) => api.listSegments(pid));
  const cohorts = useProjectQuery(['cohorts'], (pid) => api.listCohorts(pid));
  const options: RuleOptions = {
    groupTypes: (groups.data?.group_types ?? []).map((g) => g.group_type),
    segments: segments.data?.segments ?? [],
    cohorts: cohorts.data?.cohorts ?? [],
  };

  const c = draft.config;
  const set = (patch: Partial<FlagConfig>) => setDraft((d) => ({ ...d, config: { ...d.config, ...patch } }));
  const setRule = (i: number, patch: Partial<FlagRuleGroup>) => set({ rules: c.rules.map((r, j) => (j === i ? { ...r, ...patch } : r)) });
  const moveRule = (i: number, by: number) => {
    const rules = [...c.rules];
    [rules[i], rules[i + by]] = [rules[i + by], rules[i]];
    set({ rules });
  };
  const dirty = JSON.stringify(draft) !== JSON.stringify(initial);
  const split = Object.keys(c.default_weights).length > 0;
  const total = Object.values(c.default_weights).reduce((a, b) => a + b, 0);
  const variantName = (k: string) => (boolean ? (k === 'true' ? 'on' : k === 'false' ? 'off' : k) : k);
  const variantOptions = draft.variants.map((v) => <option key={v.key} value={v.key}>{variantName(v.key)}</option>);

  const save = async (e: React.FormEvent) => {
    e.preventDefault();
    if (!currentProject) return;
    setError('');
    try {
      if (split && total !== 10000) throw new Error(`The split adds up to ${percent(total)}. It must be 100%.`);
      for (const r of c.rules) {
        for (const k of r.conditions) if (!r.or_groups?.length && !k.property.trim()) throw new Error('A rule has a condition without a property.');
      }
      const variants = draft.variants.map(({ text, ...v }) => ({ ...v, value: boolean ? v.value : fromText(flag.type, text) }));
      if (new Set(variants.map((v) => v.key)).size !== variants.length || variants.some((v) => !v.key)) throw new Error('Each variant needs a name of its own.');
      setSaving(true);
      const metaChanged = JSON.stringify([draft.variants, draft.name, draft.description, draft.hash, draft.kill]) !== JSON.stringify([initial.variants, initial.name, initial.description, initial.hash, initial.kill]);
      if (metaChanged) {
        await api.updateFlagMeta(currentProject.id, flag.id, { name: draft.name.trim() || flag.key, description: draft.description.trim(), hash_attribute: draft.hash.trim() || 'distinct_id', is_kill_switch: draft.kill, variants });
      }
      await api.updateFlagConfig(
        currentProject.id,
        flag.id,
        env.id,
        { ...c, enabled: Boolean(flag.config?.enabled), overrides: c.overrides.filter((o) => o.value.trim()), prerequisites: c.prerequisites.filter((p) => p.flag_key) },
        reason.trim() || 'Changed who gets it'
      );
      await invalidate('flag-history', flag.id);
      await invalidate('flags');
      toast.success(`Saved. ${env.name} has it now.`);
    } catch (err) {
      setError(errorMessage(err));
    } finally {
      setSaving(false);
    }
  };

  return (
    <form onSubmit={save} className="max-w-4xl space-y-4">
      {!flag.config?.enabled && (
        <p className="rounded-lg bg-secondary px-4 py-2.5 text-sm">
          This flag is off in {env.name}, so everyone gets <strong>{variantName(c.off_variant_key)}</strong>. What you set here applies once you turn it on.
        </p>
      )}

      {!boolean && (
        <Section title="Variants" description="What your code can get back.">
          <div className="space-y-2">
            {draft.variants.map((v, i) => (
              <div key={i} className="flex items-start gap-2">
                <Input aria-label="Variant name" className="w-36 sm:w-44" value={v.key} onChange={(e) => setDraft((d) => ({ ...d, variants: d.variants.map((x, j) => (j === i ? { ...x, key: e.target.value.trim() } : x)) }))} />
                {flag.type === 'json' ? (
                  <Textarea aria-label="Value" rows={2} className="min-w-0 flex-1 font-mono text-xs" value={v.text} onChange={(e) => setDraft((d) => ({ ...d, variants: d.variants.map((x, j) => (j === i ? { ...x, text: e.target.value } : x)) }))} />
                ) : (
                  <Input aria-label="Value" inputMode={flag.type === 'number' ? 'decimal' : undefined} className="min-w-0 flex-1" value={v.text} onChange={(e) => setDraft((d) => ({ ...d, variants: d.variants.map((x, j) => (j === i ? { ...x, text: e.target.value } : x)) }))} />
                )}
                <Button
                  type="button" variant="ghost" size="icon" className="mt-0.5" title={v.key === c.off_variant_key ? 'Everyone gets this one when the flag is off' : 'Remove variant'}
                  disabled={draft.variants.length <= 2 || v.key === c.off_variant_key || v.key === c.default_variant_key}
                  onClick={() => {
                    const weights = { ...c.default_weights };
                    delete weights[v.key];
                    setDraft((d) => ({ ...d, variants: d.variants.filter((_, j) => j !== i), config: { ...d.config, default_weights: weights } }));
                  }}
                >
                  <X className="h-4 w-4" />
                </Button>
              </div>
            ))}
            <Button type="button" variant="ghost" size="sm" onClick={() => setDraft((d) => ({ ...d, variants: [...d.variants, { key: `variant-${d.variants.length}`, value: '', text: flag.type === 'number' ? '0' : flag.type === 'json' ? '{}' : `variant-${d.variants.length}` }] }))}>
              <Plus className="h-3.5 w-3.5" /> Add a variant
            </Button>
          </div>
        </Section>
      )}

      <Section title="People chosen by hand" description="They always get the variant you pick, whatever the rules say.">
        {c.overrides.map((o, i) => (
          <div key={i} className="mb-2 flex flex-wrap items-center gap-2 sm:flex-nowrap">
            <Select aria-label="Match by" className="w-32 flex-none" value={['distinct_id', 'email'].includes(o.attribute) ? o.attribute : 'other'} onChange={(e) => set({ overrides: c.overrides.map((x, j) => (j === i ? { ...x, attribute: e.target.value === 'other' ? '' : e.target.value } : x)) })}>
              <option value="distinct_id">Id</option>
              <option value="email">Email</option>
              <option value="other">Other…</option>
            </Select>
            {!['distinct_id', 'email'].includes(o.attribute) && <Input aria-label="Property" className="w-32 flex-none" value={o.attribute} placeholder="property" onChange={(e) => set({ overrides: c.overrides.map((x, j) => (j === i ? { ...x, attribute: e.target.value } : x)) })} />}
            <Input aria-label="Value" className="min-w-40 flex-1" value={o.value} placeholder={o.attribute === 'email' ? 'ana@example.com' : 'user_123'} onChange={(e) => set({ overrides: c.overrides.map((x, j) => (j === i ? { ...x, value: e.target.value } : x)) })} />
            <span className="text-xs text-muted">gets</span>
            <Select aria-label="Variant" className="w-32 flex-none" value={o.variant_key} onChange={(e) => set({ overrides: c.overrides.map((x, j) => (j === i ? { ...x, variant_key: e.target.value } : x)) })}>{variantOptions}</Select>
            <Button type="button" variant="ghost" size="icon" title="Remove" onClick={() => set({ overrides: c.overrides.filter((_, j) => j !== i) })}><X className="h-4 w-4" /></Button>
          </div>
        ))}
        <Button type="button" variant="ghost" size="sm" onClick={() => set({ overrides: [...c.overrides, { attribute: 'email', value: '', variant_key: c.default_variant_key }] })}>
          <Plus className="h-3.5 w-3.5" /> Add a person
        </Button>
      </Section>

      <Section title="Rules" description={c.rules.length > 1 ? 'Read from the top. The first rule that fits a person decides.' : 'For people who share something, such as a plan or a country.'}>
        <div className="space-y-3">
          {c.rules.map((r, i) => (
            <div key={i} className="rounded-lg border border-border p-3 sm:p-4">
              {r.or_groups?.length ? (
                <p className="text-sm">If {describeRule(r)}</p>
              ) : (
                <ConditionsEditor conditions={r.conditions} onChange={(conditions) => setRule(i, { conditions })} options={options} />
              )}
              <div className="mt-3 flex flex-wrap items-center gap-2 border-t border-border pt-3 text-sm">
                {r.weights && Object.keys(r.weights).length > 0 ? (
                  <span>split {Object.entries(r.weights).map(([k, w]) => `${variantName(k)} ${percent(w)}`).join(', ')}</span>
                ) : (
                  <>
                    <span className="text-xs text-muted">then</span>
                    <PercentInput label="Share of these people" value={r.rollout_bps || 10000} min={1} onChange={(rollout_bps) => setRule(i, { rollout_bps })} />
                    <span className="text-xs text-muted">of them get</span>
                    <Select aria-label="Variant" className="w-32" value={r.variant_key || c.default_variant_key} onChange={(e) => setRule(i, { variant_key: e.target.value })}>{variantOptions}</Select>
                  </>
                )}
                <span className="ml-auto flex">
                  <Button type="button" variant="ghost" size="icon" title="Move up" disabled={i === 0} onClick={() => moveRule(i, -1)}><ArrowUp className="h-4 w-4" /></Button>
                  <Button type="button" variant="ghost" size="icon" title="Move down" disabled={i === c.rules.length - 1} onClick={() => moveRule(i, 1)}><ArrowDown className="h-4 w-4" /></Button>
                  <Button type="button" variant="ghost" size="icon" title="Remove rule" onClick={() => set({ rules: c.rules.filter((_, j) => j !== i) })}><Trash2 className="h-4 w-4" /></Button>
                </span>
              </div>
            </div>
          ))}
          <Button type="button" variant="ghost" size="sm" onClick={() => set({ rules: [...c.rules, { conditions: [newCondition()], variant_key: c.default_variant_key, rollout_bps: 10000 }] })}>
            <Plus className="h-3.5 w-3.5" /> Add a rule
          </Button>
        </div>
      </Section>

      <Section title={c.rules.length || c.overrides.length ? 'Everyone else' : 'Everyone'} description="A person keeps the same answer as the share grows.">
        {!boolean && (
          <Segmented
            className="mb-4"
            label="How to share it"
            value={split ? 'split' : 'one'}
            onChange={(v) => {
              if (v === 'one') return set({ default_weights: {} });
              const each = Math.floor(10000 / draft.variants.length);
              set({ default_weights: Object.fromEntries(draft.variants.map((x, i) => [x.key, i === 0 ? 10000 - each * (draft.variants.length - 1) : each])) });
            }}
            options={[{ value: 'one', label: 'One variant' }, { value: 'split', label: 'Split between variants' }]}
          />
        )}
        {split ? (
          <div className="space-y-2">
            {draft.variants.map((v) => (
              <div key={v.key} className="flex items-center gap-3">
                <span className="w-32 truncate text-sm sm:w-44">{v.key}</span>
                <PercentInput label={`Share of ${v.key}`} value={c.default_weights[v.key] ?? 0} onChange={(w) => set({ default_weights: { ...c.default_weights, [v.key]: w } })} />
              </div>
            ))}
            <p className={cn('text-xs', total === 10000 ? 'text-muted' : 'text-negative')}>Adds up to {percent(total)}</p>
          </div>
        ) : (
          <div className="flex flex-wrap items-center gap-x-4 gap-y-3">
            <Slider aria-label="Share of people" className="w-full sm:w-64" value={[c.rollout_bps / 100]} max={100} step={1} onValueChange={([v]) => set({ rollout_bps: v * 100 })} />
            <PercentInput label="Share of people" value={c.rollout_bps} onChange={(rollout_bps) => set({ rollout_bps })} />
            <span className="text-xs text-muted">get</span>
            {boolean ? <span className="text-sm font-medium">on</span> : <Select aria-label="Variant" className="w-40" value={c.default_variant_key} onChange={(e) => set({ default_variant_key: e.target.value })}>{variantOptions}</Select>}
          </div>
        )}
      </Section>

      <Card>
        <button type="button" aria-expanded={more} onClick={() => setMore(!more)} className="flex w-full items-center justify-between rounded-xl px-5 py-3.5 text-left text-sm font-medium">
          More settings
          <span className="text-xs font-normal text-muted">{more ? 'Hide' : 'Schedule, other flags, description'}</span>
        </button>
        {more && (
          <div className="space-y-6 border-t border-border p-5">
            <div>
              <h3 className="text-sm">Changes on a date</h3>
              <p className="mb-2 text-xs text-muted">In your time zone. They apply within a minute of the time you set.</p>
              {(c.schedule ?? []).map((s, i) => (s.applied ? null : (
                <div key={i} className="mb-2 flex flex-wrap items-center gap-2">
                  <Input aria-label="When" type="datetime-local" className="w-52" value={localTime(s.at)} onChange={(e) => e.target.value && set({ schedule: c.schedule!.map((x, j) => (j === i ? { ...x, at: new Date(e.target.value).toISOString() } : x)) })} />
                  <Select
                    aria-label="What changes"
                    className="w-44"
                    value={s.enabled === false ? 'off' : s.rollout_bps !== undefined ? 'share' : 'on'}
                    onChange={(e) => set({ schedule: c.schedule!.map((x, j) => (j === i ? { at: x.at, enabled: e.target.value !== 'off', ...(e.target.value === 'share' ? { rollout_bps: 10000 } : {}) } : x)) })}
                  >
                    <option value="on">turn it on</option>
                    <option value="off">turn it off</option>
                    <option value="share">set the share to</option>
                  </Select>
                  {s.rollout_bps !== undefined && <PercentInput label="Share" value={s.rollout_bps} onChange={(rollout_bps) => set({ schedule: c.schedule!.map((x, j) => (j === i ? { ...x, rollout_bps } : x)) })} />}
                  <Button type="button" variant="ghost" size="icon" title="Remove" onClick={() => set({ schedule: c.schedule!.filter((_, j) => j !== i) })}><X className="h-4 w-4" /></Button>
                </div>
              )))}
              <Button type="button" variant="ghost" size="sm" onClick={() => set({ schedule: [...(c.schedule ?? []), { at: new Date(Math.ceil(Date.now() / 3600000 + 24) * 3600000).toISOString(), enabled: true }] })}>
                <Plus className="h-3.5 w-3.5" /> Add a date
              </Button>
            </div>
            <div>
              <h3 className="text-sm">Needs another flag</h3>
              <p className="mb-2 text-xs text-muted">People only get this flag when they also get these.</p>
              {c.prerequisites.map((p, i) => (
                <div key={i} className="mb-2 flex items-center gap-2">
                  <Select aria-label="Flag" className="max-w-xs" value={p.flag_key} onChange={(e) => set({ prerequisites: c.prerequisites.map((x, j) => (j === i ? { flag_key: e.target.value } : x)) })}>
                    <option value="">Choose a flag…</option>
                    {others.map((f) => <option key={f.id} value={f.key}>{f.key}</option>)}
                  </Select>
                  {p.variant_key && <span className="text-xs text-muted">as {p.variant_key}</span>}
                  <Button type="button" variant="ghost" size="icon" title="Remove" onClick={() => set({ prerequisites: c.prerequisites.filter((_, j) => j !== i) })}><X className="h-4 w-4" /></Button>
                </div>
              ))}
              {others.length > 0 && <Button type="button" variant="ghost" size="sm" onClick={() => set({ prerequisites: [...c.prerequisites, { flag_key: '' }] })}><Plus className="h-3.5 w-3.5" /> Add a flag</Button>}
            </div>
            <div className="grid gap-4 sm:grid-cols-2">
              <Field label="Description"><Input value={draft.description} onChange={(e) => setDraft((d) => ({ ...d, description: e.target.value }))} /></Field>
              <Field label="Keep the same answer for each" hint="A person’s id, or a property such as group:company so a whole company sees the same.">
                <Input value={draft.hash} list="hash-attributes" onChange={(e) => setDraft((d) => ({ ...d, hash: e.target.value }))} />
                <datalist id="hash-attributes">{['distinct_id', ...options.groupTypes.map((g) => `group:${g}`)].map((h) => <option key={h} value={h} />)}</datalist>
              </Field>
              {!boolean && (
                <Field label="When the flag is off"><Select value={c.off_variant_key} onChange={(e) => set({ off_variant_key: e.target.value })}>{variantOptions}</Select></Field>
              )}
            </div>
            <label className="flex items-center gap-3 text-sm"><Switch checked={draft.kill} onCheckedChange={(kill) => setDraft((d) => ({ ...d, kill }))} /> It is a kill switch, so never suggest removing it</label>
          </div>
        )}
      </Card>

      {error && <p role="alert" className="rounded-lg bg-negative/10 px-4 py-2.5 text-sm text-negative">{error}</p>}
      {dirty && (
        <div className="sticky bottom-4 z-20 flex flex-wrap items-center gap-2 rounded-xl border border-border-strong bg-surface p-2.5 pl-4 shadow-card-lg">
          <Input aria-label="Why you are changing it" value={reason} onChange={(e) => setReason(e.target.value)} placeholder="Why? (optional, kept in the history)" className="min-w-40 flex-1" />
          <Button type="button" variant="ghost" onClick={() => { setDraft(initial); setError(''); }}>Discard</Button>
          <Button type="submit" disabled={saving}>{saving ? 'Saving…' : `Save to ${env.name}`}</Button>
        </div>
      )}
    </form>
  );
}

function Section({ title, description, children }: { title: string; description: string; children: React.ReactNode }) {
  return (
    <Card className="p-4 sm:p-5">
      <h2 className="text-base">{title}</h2>
      <p className="mb-3.5 text-xs text-muted">{description}</p>
      {children}
    </Card>
  );
}

function PercentInput({ label, value, onChange, min = 0 }: { label: string; value: number; onChange: (bps: number) => void; min?: number }) {
  return (
    <span className="relative">
      <Input
        aria-label={label}
        type="number"
        min={min}
        max={100}
        step="any"
        className="w-24 pr-7 text-right tabular-nums"
        value={Number((value / 100).toFixed(2))}
        onChange={(e) => onChange(Math.round(Math.max(min, Math.min(100, Number(e.target.value) || 0)) * 100))}
      />
      <span className="pointer-events-none absolute right-3 top-2 text-sm text-muted">%</span>
    </span>
  );
}

const STAGES: Record<string, string> = {
  enabled: 'Flag', prerequisite: 'Other flags', override: 'Chosen by hand', namespace: 'Experiment group', rule: 'Rule', bucket: 'Share', default: 'Everyone else',
};
const REASONS: Record<string, string> = {
  DISABLED: 'the flag is off', PREREQUISITE_FAILED: 'they don’t get a flag this one needs', OVERRIDE: 'they were chosen by hand', NAMESPACE_EXCLUDED: 'they are in another experiment',
  RULE_MATCH: 'a rule fits them', DEFAULT_ROLLOUT: 'of the share for everyone else', NOT_IN_ROLLOUT: 'it isn’t turned on for people like them',
};

function TryIt({ flag, env }: { flag: FeatureFlag; env: Environment }) {
  const { currentProject } = useApp();
  const [who, setWho] = useState('');
  const [props, setProps] = useState('');
  const [error, setError] = useState('');
  const [result, setResult] = useState<EvalTraceResult | null>(null);

  const run = async (e: React.FormEvent) => {
    e.preventDefault();
    if (!currentProject) return;
    setError('');
    try {
      const properties: Record<string, unknown> = {};
      for (const line of props.split('\n').filter((l) => l.trim())) {
        const i = line.indexOf('=');
        if (i < 1) throw new Error(`Write “${line.trim()}” as name = value.`);
        properties[line.slice(0, i).trim()] = line.slice(i + 1).trim();
      }
      const res = await api.playground(currentProject.id, { environment_id: env.id, flag_key: flag.key, distinct_id: who.trim(), properties });
      setResult(res.result ?? null);
    } catch (err) {
      setResult(null);
      setError(errorMessage(err));
    }
  };

  return (
    <div className="grid gap-4 lg:grid-cols-2">
      <Card className="p-5">
        <form onSubmit={run} className="space-y-4">
          <Field label="Person’s id" hint="What Traction knows about them is used too."><Input value={who} onChange={(e) => setWho(e.target.value)} placeholder="user_123" required autoFocus /></Field>
          <Field label="Pretend they also have" hint="One property per line."><Textarea rows={3} value={props} onChange={(e) => setProps(e.target.value)} placeholder="plan = pro" className="font-mono" /></Field>
          {error && <p role="alert" className="text-sm text-negative">{error}</p>}
          <Button type="submit">Check what they get</Button>
        </form>
      </Card>
      <Card className="p-5" aria-live="polite">
        {!result ? (
          <EmptyState title="See what one person gets, and why" description="Nothing is recorded." className="py-8" />
        ) : (
          <>
            <p className="text-lg">They get <strong>{flag.type === 'boolean' ? (result.enabled ? 'on' : 'off') : result.variant}</strong></p>
            <p className="text-sm text-muted">because {REASONS[result.reason] ?? result.reason}.</p>
            {flag.type !== 'boolean' && <pre className="mt-3 overflow-x-auto rounded-lg bg-surface-elevated p-3 text-xs">{JSON.stringify(result.value, null, 2)}</pre>}
            <ol className="mt-5 space-y-2.5">
              {(result.trace ?? []).map((t, i) => (
                <li key={i} className="flex gap-2.5 text-sm">
                  {t.matched ? <Check className="mt-0.5 h-4 w-4 shrink-0 text-positive" aria-label="Yes" /> : <X className="mt-0.5 h-4 w-4 shrink-0 text-subtle" aria-label="No" />}
                  <span className="min-w-0"><span className="font-medium">{STAGES[t.stage] ?? t.stage}</span> <span className="text-muted [overflow-wrap:anywhere]">{t.detail}</span></span>
                </li>
              ))}
            </ol>
          </>
        )}
      </Card>
    </div>
  );
}

function UseInCode({ flag, env }: { flag: FeatureFlag; env: Environment }) {
  const [lang, setLang] = useState<'browser' | 'react' | 'node' | 'go'>('browser');
  const host = serverOrigin();
  const on = flag.type === 'boolean';
  const fallback = toText(flag.variants[0]?.value ?? '');
  const quoted = flag.type === 'string' ? `'${fallback}'` : fallback;
  const code = {
    browser: on
      ? `traction.onFeatureFlags(() => {\n  if (traction.isFeatureEnabled('${flag.key}')) {\n    // show it\n  }\n});`
      : `traction.onFeatureFlags(() => {\n  const value = traction.getFeatureFlag('${flag.key}');\n});`,
    react: on
      ? `import { useFeatureFlag } from '@traction/react';\n\nconst enabled = useFeatureFlag('${flag.key}');`
      : `import { useFeatureFlagVariant } from '@traction/react';\n\nconst value = useFeatureFlagVariant('${flag.key}', ${quoted});`,
    node: `import { Traction } from '@traction/node';\n\nconst traction = new Traction({\n  host: '${host}',\n  apiKey: process.env.TRACTION_SECRET_KEY,\n  enableLocalEvaluation: true,\n});\n\nconst result = traction.getFeatureFlagLocal('${flag.key}', 'user_123', { plan: 'pro' });\n${on ? 'if (result.enabled) {\n  // show it\n}' : 'console.log(result.value);'}`,
    go: `client := traction.New(traction.Config{\n\tHost:                  "${host}",\n\tAPIKey:                os.Getenv("TRACTION_SECRET_KEY"),\n\tEnableLocalEvaluation: true,\n})\ndefer client.Shutdown()\n\n${on ? `if client.IsFeatureEnabled("${flag.key}", "user_123", nil, false) {\n\t// show it\n}` : `value, variant := client.GetFeatureFlag("${flag.key}", "user_123", nil, nil)`}`,
  }[lang];
  const server = lang === 'node' || lang === 'go';
  const path = useProjectPath();

  return (
    <div className="max-w-3xl space-y-4">
      <Segmented label="Language" value={lang} onChange={setLang} options={[{ value: 'browser', label: 'Browser' }, { value: 'react', label: 'React' }, { value: 'node', label: 'Node' }, { value: 'go', label: 'Go' }]} />
      <CodeBlock code={code} />
      <p className="text-sm text-muted">
        {server ? 'The answer is worked out inside your server, with no request per check. Changes reach it as you save them.' : 'The answer is ready with the first page and updates when it loads again.'}{' '}
        Not installed yet? <Link className="link" to={path('setup')}>See how to connect your app</Link>.
      </p>
      <Card className="space-y-3 p-5">
        <h2 className="text-sm">Keys of {env.name}</h2>
        <KeyRow name="Public" value={env.public_write_key} note="For browsers and apps" />
        <KeyRow name="Secret" value={env.secret_api_key} note="For your servers only" secret />
      </Card>
    </div>
  );
}

function KeyRow({ name, value, note, secret }: { name: string; value: string; note: string; secret?: boolean }) {
  return (
    <div className="flex items-center gap-3 text-sm">
      <span className="w-14">{name}</span>
      <code className="min-w-0 flex-1 truncate text-muted">{secret ? `${value.slice(0, 7)}${'•'.repeat(16)}` : value}</code>
      <span className="hidden text-xs text-subtle sm:block">{note}</span>
      <CopyButton text={value} label={`Copy ${name.toLowerCase()} key`} />
    </div>
  );
}

function History({ flag, env }: { flag: FeatureFlag; env: Environment }) {
  const { currentProject } = useApp();
  const invalidate = useInvalidate();
  const confirm = useConfirm();
  const history = useProjectQuery(['flag-history', flag.id, env.id], (pid) => api.listFlagRevisions(pid, flag.id, env.id));
  const list = history.data?.revisions;

  const restore = async (r: FlagRevision) => {
    if (!currentProject) return;
    if (!(await confirm({ title: `Restore version ${r.version}?`, description: `${flag.key} goes back to how it was on ${formatDateTime(r.created_at)} in ${env.name}. The current version stays in the history.`, action: 'Restore', destructive: false }))) return;
    try {
      await api.rollbackFlag(currentProject.id, flag.id, env.id, r.version);
      await invalidate('flags');
      await invalidate('flag-history', flag.id);
      toast.success(`Version ${r.version} restored`);
    } catch (e) {
      toast.error(errorMessage(e));
    }
  };

  if (history.isError) return <Card><ErrorState error={history.error} onRetry={history.refetch} /></Card>;
  if (!list) return <Card><SkeletonRows rows={4} /></Card>;
  if (list.length === 0) return <Card><EmptyState title="No changes yet" description={`Created ${formatDate(flag.created_at)}. Every change in ${env.name} is kept here, and you can go back to any of them.`} /></Card>;
  return (
    <Card className="max-w-3xl">
      <ol className="divide-y divide-border">
        {list.map((r, i) => (
          <li key={r.id} className="flex items-center gap-4 px-5 py-3.5">
            <span className="w-8 shrink-0 text-sm tabular-nums text-subtle">{r.version}</span>
            <div className="min-w-0 flex-1">
              <div className="truncate text-sm font-medium">{r.reason || 'Changed'}</div>
              <div className="text-xs text-muted" title={formatDateTime(r.created_at)}>
                {summary(r)} · {r.actor_email || (r.actor_id === 'scheduler' ? 'On schedule' : 'System')}, {formatRelativeTime(r.created_at)}
              </div>
            </div>
            {i === 0 ? <Badge variant="positive">Current</Badge> : <Button variant="secondary" size="sm" onClick={() => void restore(r)}>Restore</Button>}
          </li>
        ))}
      </ol>
    </Card>
  );
}

function summary(r: FlagRevision): string {
  try {
    const c = JSON.parse(r.snapshot_json) as Partial<FlagConfig>;
    const share = Object.keys(c.default_weights ?? {}).length ? 'split between variants' : `${percent(c.rollout_bps ?? 0)} of people`;
    return `${c.enabled ? 'On' : 'Off'}, ${share}${c.rules?.length ? `, ${plural(c.rules.length, 'rule')}` : ''}`;
  } catch {
    return `Version ${r.version}`;
  }
}
