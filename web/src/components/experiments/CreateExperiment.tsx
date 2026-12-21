import { useState } from 'react';
import { Link } from 'react-router-dom';
import { ChevronRight, Plus } from 'lucide-react';
import { api, type Experiment } from '@/lib/api';
import { useProjectQuery } from '@/lib/query';
import { useProjectPath } from '@/lib/url';
import { cn, plural } from '@/lib/utils';
import { useApp } from '@/context/AppContext';
import { Button } from '@/components/ui/button';
import { Dialog, SheetBody, SheetContent, SheetFooter, SheetHeader } from '@/components/ui/dialog';
import { Field, Input, Select, Textarea } from '@/components/ui/input';
import { errorMessage } from '@/components/ui/page';
import { ToggleRow } from '@/components/settings/form';
import { MetricDialog, useMetrics } from './Metrics';
import { useSampleSize } from './Planning';

export function CreateExperiment({ open, onClose, onCreated }: { open: boolean; onClose: () => void; onCreated: (e: Experiment) => void }) {
  return (
    <Dialog open={open} onOpenChange={(o) => !o && onClose()}>
      <SheetContent>
        <Form onClose={onClose} onCreated={onCreated} />
      </SheetContent>
    </Dialog>
  );
}

function Form({ onClose, onCreated }: { onClose: () => void; onCreated: (e: Experiment) => void }) {
  const { currentProject } = useApp();
  const path = useProjectPath();
  const [name, setName] = useState('');
  const [hypothesis, setHypothesis] = useState('');
  const [envChoice, setEnvChoice] = useState('');
  const [flagId, setFlagId] = useState('');
  const [controlChoice, setControlChoice] = useState('');
  const [metricId, setMetricId] = useState('');
  const [others, setOthers] = useState<Record<string, 'secondary' | 'guardrail'>>({});
  const [change, setChange] = useState('15');
  const [minDays, setMinDays] = useState(7);
  const [autoStop, setAutoStop] = useState(true);
  const [more, setMore] = useState(false);
  const [addingMetric, setAddingMetric] = useState(false);
  const [saving, setSaving] = useState(false);
  const [error, setError] = useState('');

  const envs = useProjectQuery(['environments'], (pid) => api.listEnvironments(pid));
  const envList = envs.data?.environments ?? [];
  const envId = envChoice || (envList.find((e) => e.is_default) ?? envList[0])?.id || '';
  const flags = useProjectQuery(['flags', envId, ''], (pid) => api.listFlags(pid, envId), { enabled: envId !== '' });
  const metrics = useMetrics();
  const flagList = (flags.data?.flags ?? []).filter((f) => !f.archived_at);
  const flag = flagList.find((f) => f.id === flagId);
  const versions = flag?.variants?.length
    ? flag.variants.map((v) => ({ key: v.key, name: v.name || v.key }))
    : [{ key: 'false', name: 'Control' }, { key: 'true', name: 'Treatment' }];
  const control = versions.some((v) => v.key === controlChoice) ? controlChoice : versions[0].key;
  const plan = useSampleSize({ metricId, change, variants: versions.length, enabled: metricId !== '' });
  const needed = metricId ? (plan.data?.total_required ?? 0) : 0;
  const metricList = metrics.data?.metrics ?? [];

  const submit = async (e: React.FormEvent) => {
    e.preventDefault();
    setSaving(true);
    setError('');
    // A quick click must not lose how many people it takes.
    const people = plan.data ?? (await plan.refetch()).data;
    const weight = Math.floor(10000 / versions.length);
    try {
      const { experiment } = await api.createExperiment(currentProject!.id, {
        name: name.trim(),
        hypothesis: hypothesis.trim(),
        flag_id: flagId,
        environment_id: envId,
        variants: versions.map((v, i) => ({ ...v, is_control: v.key === control, weight_bps: i === 0 ? 10000 - weight * (versions.length - 1) : weight })),
        metrics: [
          { metric_id: metricId, role: 'primary' },
          ...Object.entries(others).filter(([id]) => id !== metricId).map(([metric_id, role]) => ({ metric_id, role })),
        ],
        min_sample_size: Math.max(0, people?.total_required ?? 0),
        min_days: minDays,
        auto_stop_on_guardrail: autoStop,
      });
      onCreated(experiment);
    } catch (err) {
      setError(errorMessage(err));
      setSaving(false);
    }
  };

  return (
    <form onSubmit={submit} className="flex min-h-0 flex-1 flex-col">
      <SheetHeader title="New experiment" description="Shows different versions to different people, and measures which one works better. Nothing changes until you start it." />
      <SheetBody className="space-y-5">
        <Field label="Name"><Input value={name} onChange={(e) => setName(e.target.value)} placeholder="Shorter sign-up form" required autoFocus /></Field>

        <Field
          label="Feature flag"
          hint={
            flags.data && flagList.length === 0 ? (
              <>There are no flags yet. <Link className="link" to={path('flags?new=1')}>Create one</Link> with the versions to compare.</>
            ) : flag ? (
              `Splits people evenly between ${versions.map((v) => v.name).join(', ')}.`
            ) : (
              'Its values are the versions people see.'
            )
          }
        >
          <Select value={flagId} onChange={(e) => setFlagId(e.target.value)} required>
            <option value="">Choose a flag</option>
            {flagList.map((f) => <option key={f.id} value={f.id}>{f.key}</option>)}
          </Select>
        </Field>
        {flag && (
          <Field label="The version you have today" hint="The others are compared with it.">
            <Select value={control} onChange={(e) => setControlChoice(e.target.value)}>
              {versions.map((v) => <option key={v.key} value={v.key}>{v.name}{v.name.toLowerCase() !== v.key.toLowerCase() ? ` (${v.key})` : ''}</option>)}
            </Select>
          </Field>
        )}

        <div>
          <div className="flex items-end gap-2">
            <Field label="Main metric" className="min-w-0 flex-1">
              <Select value={metricId} onChange={(e) => setMetricId(e.target.value)} required>
                <option value="">What should get better?</option>
                {metricList.map((m) => <option key={m.id} value={m.id}>{m.name}</option>)}
              </Select>
            </Field>
            <Button type="button" variant="secondary" onClick={() => setAddingMetric(true)}><Plus className="h-4 w-4" /> New metric</Button>
          </div>
          {metricId && plan.data && (
            <p className="mt-2 text-xs text-muted">
              {needed > 0
                ? `Takes about ${needed.toLocaleString('en-US')} people${plan.data.estimated_days > 0 ? `, or ${plural(plan.data.estimated_days, 'day')} at your traffic,` : ''} to notice a change of ${change}%.`
                : 'There is not enough data on this metric yet to say how many people it takes.'}
            </p>
          )}
        </div>

        <Field label="What do you expect? (optional)">
          <Textarea rows={2} value={hypothesis} onChange={(e) => setHypothesis(e.target.value)} placeholder="Fewer fields will get more people to finish signing up." />
        </Field>

        <div className="border-t border-border pt-4">
          <button type="button" aria-expanded={more} onClick={() => setMore(!more)} className="flex items-center gap-1.5 text-sm font-medium">
            <ChevronRight className={cn('h-4 w-4 text-muted transition-transform', more && 'rotate-90')} /> More options
          </button>
          {more && (
            <div className="mt-4 space-y-5">
              {envList.length > 1 && (
                <Field label="Environment">
                  <Select value={envId} onChange={(e) => { setEnvChoice(e.target.value); setFlagId(''); }}>
                    {envList.map((e) => <option key={e.id} value={e.id}>{e.name}</option>)}
                  </Select>
                </Field>
              )}
              {metricList.some((m) => m.id !== metricId) && (
                <fieldset>
                  <legend className="mb-1.5 text-xs font-medium">Other metrics</legend>
                  <ul className="space-y-2">
                    {metricList.filter((m) => m.id !== metricId).map((m) => (
                      <li key={m.id} className="flex items-center gap-3">
                        <span className="min-w-0 flex-1 truncate text-sm">{m.name}</span>
                        <Select
                          aria-label={`Use ${m.name}`}
                          className="w-44"
                          value={others[m.id] ?? ''}
                          onChange={(e) =>
                            setOthers((prev) => {
                              const next = { ...prev };
                              if (e.target.value) next[m.id] = e.target.value as 'secondary' | 'guardrail';
                              else delete next[m.id];
                              return next;
                            })
                          }
                        >
                          <option value="">Don’t measure</option>
                          <option value="secondary">Also measure</option>
                          <option value="guardrail">Must not get worse</option>
                        </Select>
                      </li>
                    ))}
                  </ul>
                </fieldset>
              )}
              <ToggleRow
                label="Stop if something gets worse"
                hint="If a metric that must not get worse does, the experiment pauses and the flag turns off."
                checked={autoStop}
                onChange={setAutoStop}
              />
              <div className="grid gap-4 sm:grid-cols-2">
                <Field label="Run for at least" hint="A full week covers workdays and weekends.">
                  <span className="flex items-center gap-2 text-sm"><Input type="number" min={1} max={365} required value={minDays || ''} onChange={(e) => setMinDays(Number(e.target.value))} className="w-24" /> days</span>
                </Field>
                <Field label="Smallest change to notice" hint="Smaller changes take more people.">
                  <span className="flex items-center gap-2 text-sm"><Input type="number" min={1} max={500} required value={change} onChange={(e) => setChange(e.target.value)} className="w-24" /> %</span>
                </Field>
              </div>
            </div>
          )}
        </div>
      </SheetBody>
      <SheetFooter>
        {error && <p role="alert" className="mr-auto text-sm text-negative">{error}</p>}
        <Button type="button" variant="secondary" onClick={onClose}>Cancel</Button>
        <Button type="submit" disabled={saving}>{saving ? 'Creating…' : 'Create experiment'}</Button>
      </SheetFooter>
      <MetricDialog open={addingMetric} onClose={() => setAddingMetric(false)} onCreated={(m) => setMetricId(m.id)} />
    </form>
  );
}
