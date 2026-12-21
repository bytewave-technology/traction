import { useState } from 'react';
import { Plus, Trash2 } from 'lucide-react';
import { toast } from 'sonner';
import { api, type Namespace } from '@/lib/api';
import { useInvalidate, useProjectQuery } from '@/lib/query';
import { plural } from '@/lib/utils';
import { useApp } from '@/context/AppContext';
import { Card } from '@/components/ui/badge';
import { Button } from '@/components/ui/button';
import { useConfirm } from '@/components/ui/confirm';
import { Dialog, DialogContent, DialogDescription, DialogHeader, DialogTitle } from '@/components/ui/dialog';
import { Field, Input, Select } from '@/components/ui/input';
import { EmptyState, ErrorState, errorMessage, SkeletonRows } from '@/components/ui/page';
import { useMetrics } from './Metrics';
import { formatResult, isShare } from './shared';

/** How many people it takes to notice a change of `change` percent. */
export function useSampleSize(o: { metricId: string; rate?: string; change: string; variants: number; enabled?: boolean }) {
  const change = Number(o.change);
  const params: Record<string, string> = { mde_pct: o.change, variants: String(o.variants) };
  if (o.metricId) params.metric_id = o.metricId;
  else if (o.rate) params.baseline_rate = String(Number(o.rate) / 100);
  return useProjectQuery(['sample-size', params], (pid) => api.powerCalc(pid, params), {
    enabled: o.enabled !== false && change > 0,
    // An answer to other numbers must not pass for the answer to these.
    keepPrevious: false,
  });
}

export function SampleSize() {
  const metrics = useMetrics();
  const [metricId, setMetricId] = useState('');
  const [rate, setRate] = useState('10');
  const [change, setChange] = useState('15');
  const [variants, setVariants] = useState('2');
  const valid = Number(change) > 0 && (metricId !== '' || (Number(rate) > 0 && Number(rate) < 100));
  const q = useSampleSize({ metricId, rate, change, variants: Number(variants), enabled: valid });
  const r = q.data;
  const metric = metrics.data?.metrics?.find((m) => m.id === metricId);

  return (
    <Card className="grid gap-8 p-5 md:grid-cols-2">
      <div className="space-y-4">
        <p className="text-sm text-muted">The smaller the change you want to notice, the more people it takes.</p>
        <Field label="Metric" hint={metricId ? 'Today’s result comes from your last 30 days.' : undefined}>
          <Select value={metricId} onChange={(e) => setMetricId(e.target.value)}>
            <option value="">I’ll type today’s result</option>
            {(metrics.data?.metrics ?? []).map((m) => <option key={m.id} value={m.id}>{m.name}</option>)}
          </Select>
        </Field>
        {!metricId && (
          <Field label="Share of people who do it today">
            <span className="flex items-center gap-2 text-sm"><Input type="number" min={0.1} max={99} step="any" value={rate} onChange={(e) => setRate(e.target.value)} className="w-28" /> %</span>
          </Field>
        )}
        <Field label="Smallest change worth noticing" hint={metricId || !valid ? undefined : `From ${Number(rate)}% to ${Number((Number(rate) * (1 + Number(change) / 100)).toFixed(2))}%.`}>
          <span className="flex items-center gap-2 text-sm"><Input type="number" min={1} step="any" value={change} onChange={(e) => setChange(e.target.value)} className="w-28" /> %</span>
        </Field>
        <Field label="Versions, with the current one">
          <Select value={variants} onChange={(e) => setVariants(e.target.value)} className="w-28">
            {[2, 3, 4, 5].map((n) => <option key={n}>{n}</option>)}
          </Select>
        </Field>
      </div>
      <div aria-live="polite" className="self-center rounded-lg bg-surface-elevated p-5">
        {!valid ? (
          <p className="text-sm text-muted">Fill in the numbers to see how many people it takes.</p>
        ) : q.isError ? (
          <p className="text-sm text-negative">{errorMessage(q.error)}</p>
        ) : !r ? (
          <SkeletonRows rows={2} className="p-0" />
        ) : r.total_required <= 0 ? (
          <p className="text-sm text-muted">There is not enough data on this metric yet. Type today’s result instead.</p>
        ) : (
          <>
            <div className="text-2xl font-semibold tabular-nums">{r.total_required.toLocaleString('en-US')} people</div>
            <p className="mt-1 text-sm text-muted">{r.per_variant.toLocaleString('en-US')} for each version.</p>
            {metric && isShare(metric.type) && <p className="mt-3 text-sm">Today {formatResult(metric, r.baseline_rate)} of your visitors do it.</p>}
            {r.estimated_days > 0 && <p className="mt-1 text-sm">About {plural(r.estimated_days, 'day')} at the traffic of the last month.</p>}
            <p className="mt-3 text-xs text-muted">With this many, a real change of that size is noticed 8 times out of 10, and a change that isn’t there looks real 1 time out of 20.</p>
          </>
        )}
      </div>
    </Card>
  );
}

/** Groups of experiments that never share a person ("namespaces" in the API). */
export function ExclusionGroups() {
  const { currentProject } = useApp();
  const confirm = useConfirm();
  const invalidate = useInvalidate();
  const [creating, setCreating] = useState(false);
  const q = useProjectQuery(['namespaces'], (pid) => api.listNamespaces(pid));

  const remove = async (n: Namespace) => {
    const used = Object.keys(n.allocations ?? {}).length;
    if (!(await confirm({ title: `Delete the group “${n.name || n.key}”?`, description: used ? `${plural(used, 'experiment')} in it can then reach the same people.` : 'No experiment is in it.', action: 'Delete group' }))) return;
    try {
      await api.deleteNamespace(currentProject!.id, n.id);
      await invalidate('namespaces');
      toast.success('Group deleted');
    } catch (e) {
      toast.error(errorMessage(e));
    }
  };

  const add = <Button size="sm" onClick={() => setCreating(true)}><Plus className="h-4 w-4" /> New group</Button>;
  return (
    <>
      <div className="mb-3 flex flex-wrap items-start justify-between gap-3">
        <p className="max-w-2xl text-sm text-muted">
          Experiments in the same group never reach the same person, so two changes to one page don’t blur each other’s results. Put an experiment in one when you create it through the API, with <code>namespace_id</code>.
        </p>
        {q.data?.namespaces?.length ? add : null}
      </div>
      <Card>
        {q.isError && !q.data ? (
          <ErrorState error={q.error} onRetry={q.refetch} />
        ) : !q.data ? (
          <SkeletonRows rows={2} />
        ) : !q.data.namespaces?.length ? (
          <EmptyState title="No groups" description="You only need one when several experiments change the same thing." action={add} />
        ) : (
          <ul className="divide-y divide-border">
            {q.data.namespaces.map((n) => (
              <li key={n.id} className="flex items-center gap-4 px-4 py-3 sm:px-5">
                <div className="min-w-0 flex-1">
                  <div className="font-medium">{n.name || n.key}</div>
                  <p className="text-xs text-muted [overflow-wrap:anywhere]"><code>{n.id}</code>, {plural(Object.keys(n.allocations ?? {}).length, 'experiment')}</p>
                </div>
                <Button variant="ghost" size="icon" title={`Delete ${n.name || n.key}`} onClick={() => remove(n)}><Trash2 className="h-4 w-4" /></Button>
              </li>
            ))}
          </ul>
        )}
      </Card>
      <Dialog open={creating} onOpenChange={setCreating}>
        <DialogContent className="max-w-md">
          <GroupForm onClose={() => setCreating(false)} />
        </DialogContent>
      </Dialog>
    </>
  );
}

function GroupForm({ onClose }: { onClose: () => void }) {
  const { currentProject } = useApp();
  const invalidate = useInvalidate();
  const [name, setName] = useState('');
  const [error, setError] = useState('');
  return (
    <form
      onSubmit={async (e) => {
        e.preventDefault();
        try {
          const key = name.trim().toLowerCase().replace(/[^a-z0-9]+/g, '_').replace(/^_|_$/g, '') || 'group';
          await api.createNamespace(currentProject!.id, { key, name: name.trim() });
          await invalidate('namespaces');
          toast.success('Group created');
          onClose();
        } catch (err) {
          setError((err as { status?: number }).status === 409 ? 'There is already a group with this name.' : errorMessage(err));
        }
      }}
    >
      <DialogHeader>
        <DialogTitle>New group</DialogTitle>
        <DialogDescription>Name it after what the experiments have in common.</DialogDescription>
      </DialogHeader>
      <Field label="Name" error={error || undefined}><Input value={name} onChange={(e) => setName(e.target.value)} placeholder="Pricing page" required autoFocus /></Field>
      <div className="mt-6 flex justify-end gap-2">
        <Button type="button" variant="secondary" onClick={onClose}>Cancel</Button>
        <Button type="submit" disabled={!name.trim()}>Create group</Button>
      </div>
    </form>
  );
}
