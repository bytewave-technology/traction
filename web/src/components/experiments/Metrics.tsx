import { useState } from 'react';
import { Plus, Trash2 } from 'lucide-react';
import { toast } from 'sonner';
import { api, type Metric } from '@/lib/api';
import { useInvalidate, useProjectQuery } from '@/lib/query';
import { plural } from '@/lib/utils';
import { useApp } from '@/context/AppContext';
import { Badge, Card } from '@/components/ui/badge';
import { Button } from '@/components/ui/button';
import { useConfirm } from '@/components/ui/confirm';
import { Dialog, DialogContent, DialogDescription, DialogHeader, DialogTitle } from '@/components/ui/dialog';
import { Field, Input, Select } from '@/components/ui/input';
import { EmptyState, ErrorState, errorMessage, SkeletonRows } from '@/components/ui/page';
import { ToggleRow } from '@/components/settings/form';
import { METRIC_TYPES } from './shared';

export const useMetrics = () => useProjectQuery(['metrics'], (pid) => api.listMetrics(pid));

const describe = (m: Metric) => {
  const event = m.event_name || 'any event';
  const what = m.type === 'ratio' ? `${event} per ${m.denominator_event || 'person'}` : m.property_name ? `${m.property_name} of ${event}` : event;
  return `${METRIC_TYPES[m.type]?.label ?? m.type}: ${what}, within ${plural(Math.max(1, Math.round(m.window_hours / 24)), 'day')}`;
};

export function MetricList() {
  const { currentProject } = useApp();
  const confirm = useConfirm();
  const invalidate = useInvalidate();
  const [creating, setCreating] = useState(false);
  const metrics = useMetrics();
  const experiments = useProjectQuery(['experiments'], (pid) => api.listExperiments(pid));

  const remove = async (m: Metric) => {
    const used = (experiments.data?.experiments ?? []).filter((e) => e.metrics?.some((x) => x.metric_id === m.id));
    const ok = await confirm({
      title: `Delete the metric “${m.name}”?`,
      description: used.length ? `It disappears from the results of ${used.map((e) => `“${e.name}”`).join(', ')}. This can’t be undone.` : 'No experiment uses it.',
      action: 'Delete metric',
    });
    if (!ok) return;
    try {
      await api.deleteMetric(currentProject!.id, m.id);
      await Promise.all([invalidate('metrics'), invalidate('experiment-results')]);
      toast.success('Metric deleted');
    } catch (e) {
      toast.error(errorMessage(e));
    }
  };

  const add = <Button size="sm" onClick={() => setCreating(true)}><Plus className="h-4 w-4" /> New metric</Button>;
  return (
    <>
      <div className="mb-3 flex flex-wrap items-center justify-between gap-3">
        <p className="text-sm text-muted">What an experiment is judged by, counted from your events.</p>
        {metrics.data?.metrics?.length ? add : null}
      </div>
      <Card>
        {metrics.isError && !metrics.data ? (
          <ErrorState error={metrics.error} onRetry={metrics.refetch} />
        ) : !metrics.data ? (
          <SkeletonRows rows={3} />
        ) : !metrics.data.metrics?.length ? (
          <EmptyState title="No metrics yet" description="For example, the share of people who finish signing up." action={add} />
        ) : (
          <ul className="divide-y divide-border">
            {metrics.data.metrics.map((m) => (
              <li key={m.id} className="flex items-center gap-4 px-4 py-3 sm:px-5">
                <div className="min-w-0 flex-1">
                  <div className="flex flex-wrap items-center gap-2">
                    <span className="font-medium">{m.name}</span>
                    {m.is_guardrail && <Badge variant="warning">Safety</Badge>}
                    {m.direction === 'decrease_is_good' && <Badge>Lower is better</Badge>}
                  </div>
                  <p className="text-xs text-muted [overflow-wrap:anywhere]">{describe(m)}</p>
                </div>
                <Button variant="ghost" size="icon" title={`Delete ${m.name}`} onClick={() => remove(m)}><Trash2 className="h-4 w-4" /></Button>
              </li>
            ))}
          </ul>
        )}
      </Card>
      <MetricDialog open={creating} onClose={() => setCreating(false)} />
    </>
  );
}

export function MetricDialog({ open, onClose, onCreated }: { open: boolean; onClose: () => void; onCreated?: (m: Metric) => void }) {
  return (
    <Dialog open={open} onOpenChange={(o) => !o && onClose()}>
      <DialogContent>
        <MetricForm onClose={onClose} onCreated={onCreated} />
      </DialogContent>
    </Dialog>
  );
}

function MetricForm({ onClose, onCreated }: { onClose: () => void; onCreated?: (m: Metric) => void }) {
  const { currentProject } = useApp();
  const invalidate = useInvalidate();
  const events = useProjectQuery(['event-names', '12m'], (pid) => api.listEventNames(pid, '12m'));
  const [name, setName] = useState('');
  const [type, setType] = useState<Metric['type']>('binomial');
  const [event, setEvent] = useState('');
  const [per, setPer] = useState('');
  const [property, setProperty] = useState('');
  const [days, setDays] = useState(7);
  const [lower, setLower] = useState(false);
  const [guardrail, setGuardrail] = useState(false);
  const [error, setError] = useState('');
  const [saving, setSaving] = useState(false);
  const usesProperty = type === 'revenue' || type === 'continuous' || type === 'ratio';

  return (
    <form
      onSubmit={async (e) => {
        e.preventDefault();
        // It can be open over the form of a new experiment.
        e.stopPropagation();
        setSaving(true);
        setError('');
        try {
          const { metric } = await api.createMetric(currentProject!.id, {
            name: name.trim(),
            type,
            event_name: event.trim(),
            denominator_event: type === 'ratio' ? per.trim() : '',
            property_name: usesProperty ? property.trim() : '',
            direction: lower ? 'decrease_is_good' : 'increase_is_good',
            is_guardrail: guardrail,
            window_hours: days * 24,
          });
          await invalidate('metrics');
          toast.success('Metric created');
          onCreated?.(metric);
          onClose();
        } catch (err) {
          setError(errorMessage(err));
          setSaving(false);
        }
      }}
    >
      <DialogHeader>
        <DialogTitle>New metric</DialogTitle>
        <DialogDescription>People count from the moment they first see a version.</DialogDescription>
      </DialogHeader>
      <div className="space-y-4">
        <Field label="Name"><Input value={name} onChange={(e) => setName(e.target.value)} placeholder="Finished signing up" required autoFocus /></Field>
        <Field label="What to measure" hint={METRIC_TYPES[type].hint}>
          <Select value={type} onChange={(e) => setType(e.target.value as Metric['type'])}>
            {(['binomial', 'count', 'revenue', 'retention', 'ratio'] as const).map((t) => <option key={t} value={t}>{METRIC_TYPES[t].label}</option>)}
          </Select>
        </Field>
        <Field label="Event"><Input list="metric-events" value={event} onChange={(e) => setEvent(e.target.value)} placeholder="signup_completed" required /></Field>
        {type === 'ratio' && <Field label="For each"><Input list="metric-events" value={per} onChange={(e) => setPer(e.target.value)} placeholder="$pageview" required /></Field>}
        {usesProperty && (
          <Field label={type === 'ratio' ? 'Property to add up (optional)' : 'Property to add up'} hint="A number sent with the event.">
            <Input value={property} onChange={(e) => setProperty(e.target.value)} placeholder="amount" required={type !== 'ratio'} />
          </Field>
        )}
        <datalist id="metric-events">{(events.data?.event_names ?? []).map((n) => <option key={n} value={n} />)}</datalist>
        <Field label="Count what happens within">
          <span className="flex items-center gap-2 text-sm">
            <Input type="number" min={1} max={90} required value={days || ''} onChange={(e) => setDays(Number(e.target.value))} className="w-24" /> days
          </span>
        </Field>
        <ToggleRow label="Lower is better" hint="For things you want less of, such as errors." checked={lower} onChange={setLower} />
        <ToggleRow label="Safety metric" hint="Something that must not get worse. Any experiment that measures it warns you if it does." checked={guardrail} onChange={setGuardrail} />
        {error && <p role="alert" className="text-sm text-negative">{error}</p>}
      </div>
      <div className="mt-6 flex justify-end gap-2">
        <Button type="button" variant="secondary" onClick={onClose}>Cancel</Button>
        <Button type="submit" disabled={saving}>{saving ? 'Creating…' : 'Create metric'}</Button>
      </div>
    </form>
  );
}
