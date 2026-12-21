import { useState } from 'react';
import { Plus, Trash2 } from 'lucide-react';
import { toast } from 'sonner';
import { api, type Webhook } from '@/lib/api';
import { useInvalidate, useProjectQuery } from '@/lib/query';
import { formatRelativeTime } from '@/lib/utils';
import { useApp } from '@/context/AppContext';
import { Badge, Card } from '@/components/ui/badge';
import { Button } from '@/components/ui/button';
import { useConfirm } from '@/components/ui/confirm';
import { Dialog, DialogContent, DialogDescription, DialogHeader, DialogTitle } from '@/components/ui/dialog';
import { Field, Input, Select } from '@/components/ui/input';
import { EmptyState, ErrorState, errorMessage, SkeletonRows } from '@/components/ui/page';
import { SectionHead } from './form';

const EVENTS: { id: string; label: string }[] = [
  { id: 'error.created', label: 'A new error appears' },
  { id: 'flag.updated', label: 'A feature flag changes' },
  { id: 'flag.created', label: 'A feature flag is created' },
  { id: 'experiment.guardrail', label: 'An experiment makes a safety metric worse' },
  { id: 'experiment.shipped', label: 'An experiment’s winner is shipped' },
  { id: 'survey.response', label: 'Someone answers a survey' },
];
const FORMATS: Record<Webhook['format'], { name: string; placeholder: string }> = {
  slack: { name: 'Slack', placeholder: 'https://hooks.slack.com/services/…' },
  discord: { name: 'Discord', placeholder: 'https://discord.com/api/webhooks/…' },
  json: { name: 'Any address (JSON)', placeholder: 'https://example.com/hooks/traction' },
};

const eventNames = (events: string[]) =>
  !events?.length || events.includes('*') ? 'Everything' : events.map((id) => EVENTS.find((e) => e.id === id)?.label ?? id).join(', ');

/** Messages sent out when something happens in the project. */
export function AlertSettings() {
  const { currentProject } = useApp();
  const confirm = useConfirm();
  const invalidate = useInvalidate();
  const [adding, setAdding] = useState(false);
  const [testing, setTesting] = useState('');
  const q = useProjectQuery(['webhooks'], (pid) => api.listWebhooks(pid));
  if (!currentProject) return null;
  const pid = currentProject.id;

  const test = async (w: Webhook) => {
    setTesting(w.id);
    try {
      const { status } = await api.testWebhook(pid, w.id);
      if (status > 0 && status < 400) toast.success(`Test alert sent to ${w.name}`);
      else toast.error(status ? `${w.name} answered with error ${status}. Check the address.` : `${w.name} did not answer. Check the address.`);
    } catch (e) {
      // 502: the request to the address itself failed.
      toast.error((e as { status?: number }).status === 502 ? `${w.name} can’t be reached. Check the address.` : errorMessage(e));
    } finally {
      setTesting('');
      invalidate('webhooks');
    }
  };

  const remove = async (w: Webhook) => {
    if (!(await confirm({ title: `Delete the alert “${w.name}”?`, description: 'Nothing more is sent to it.', action: 'Delete alert' }))) return;
    try {
      await api.deleteWebhook(pid, w.id);
      await invalidate('webhooks');
      toast.success('Alert deleted');
    } catch (e) {
      toast.error(errorMessage(e));
    }
  };

  return (
    <Card>
      <SectionHead
        title="Alerts"
        description="Sends a message to Slack, Discord or an address of yours when something happens in this project."
        action={<Button size="sm" onClick={() => setAdding(true)}><Plus className="h-4 w-4" /> Add alert</Button>}
      />
      <div className="border-t border-border">
        {q.isError && !q.data ? (
          <ErrorState error={q.error} onRetry={q.refetch} />
        ) : !q.data ? (
          <SkeletonRows rows={2} />
        ) : !q.data.webhooks?.length ? (
          <EmptyState title="No alerts" description="Hear about new errors in the channel your team already reads." className="py-10" />
        ) : (
          <ul className="divide-y divide-border">
            {q.data.webhooks.map((w) => (
              <li key={w.id} className="flex flex-wrap items-center gap-x-4 gap-y-2 px-5 py-3.5">
                <div className="min-w-0 flex-1 basis-56">
                  <div className="flex flex-wrap items-center gap-2">
                    <span className="font-medium">{w.name}</span>
                    <Badge>{w.format === 'json' ? 'JSON' : (FORMATS[w.format]?.name ?? w.format)}</Badge>
                    {w.last_status >= 400 || w.last_error ? <Badge variant="negative">Last one failed{w.last_status ? ` (${w.last_status})` : ''}</Badge> : null}
                  </div>
                  <p className="mt-0.5 text-xs text-muted">{eventNames(w.events)}</p>
                  <p className="truncate text-xs text-subtle" title={w.url}>
                    {w.url}
                    {w.last_status > 0 && w.last_fired_at && `, last sent ${formatRelativeTime(w.last_fired_at)}`}
                  </p>
                </div>
                <div className="flex items-center gap-1">
                  <Button variant="secondary" size="sm" disabled={testing === w.id} onClick={() => test(w)}>{testing === w.id ? 'Sending…' : 'Send a test'}</Button>
                  <Button variant="ghost" size="icon" title={`Delete ${w.name}`} onClick={() => remove(w)}><Trash2 className="h-4 w-4" /></Button>
                </div>
              </li>
            ))}
          </ul>
        )}
      </div>
      <Dialog open={adding} onOpenChange={setAdding}>
        <DialogContent>
          <AlertForm
            onCancel={() => setAdding(false)}
            onCreate={async (payload) => {
              await api.createWebhook(pid, payload);
              await invalidate('webhooks');
              setAdding(false);
              toast.success('Alert added. Send a test to check it.');
            }}
          />
        </DialogContent>
      </Dialog>
    </Card>
  );
}

function AlertForm({ onCreate, onCancel }: { onCreate: (p: Partial<Webhook>) => Promise<void>; onCancel: () => void }) {
  const [format, setFormat] = useState<Webhook['format']>('slack');
  const [name, setName] = useState('');
  const [url, setUrl] = useState('');
  const [secret, setSecret] = useState('');
  const [events, setEvents] = useState(['error.created', 'experiment.guardrail']);
  const [error, setError] = useState('');
  const [saving, setSaving] = useState(false);
  return (
    <form
      onSubmit={async (e) => {
        e.preventDefault();
        if (events.length === 0) return setError('Choose at least one thing to hear about.');
        setSaving(true);
        setError('');
        try {
          await onCreate({ name: name.trim() || FORMATS[format].name.split(' (')[0], url: url.trim(), format, events, enabled: true, ...(format === 'json' && secret && { secret }) });
        } catch (err) {
          setError(errorMessage(err));
          setSaving(false);
        }
      }}
    >
      <DialogHeader>
        <DialogTitle>Add alert</DialogTitle>
        <DialogDescription>In Slack and Discord, create an incoming webhook for the channel and paste its address here.</DialogDescription>
      </DialogHeader>
      <div className="space-y-4">
        <div className="grid gap-4 sm:grid-cols-2">
          <Field label="Send to">
            <Select value={format} onChange={(e) => setFormat(e.target.value as Webhook['format'])}>
              {Object.entries(FORMATS).map(([id, f]) => <option key={id} value={id}>{f.name}</option>)}
            </Select>
          </Field>
          <Field label="Name"><Input value={name} onChange={(e) => setName(e.target.value)} placeholder="#alerts" /></Field>
        </div>
        <Field label="Address">
          <Input type="url" value={url} onChange={(e) => setUrl(e.target.value)} placeholder={FORMATS[format].placeholder} required />
        </Field>
        {format === 'json' && (
          <Field label="Signing secret (optional)" hint="Signs each message with HMAC-SHA256 in the X-Traction-Signature header, so your server can check who sent it.">
            <Input value={secret} onChange={(e) => setSecret(e.target.value)} autoComplete="off" />
          </Field>
        )}
        <fieldset>
          <legend className="mb-1.5 text-xs font-medium">When</legend>
          {EVENTS.map((ev) => (
            <label key={ev.id} className="flex cursor-pointer items-center gap-2.5 py-1 text-sm">
              <input
                type="checkbox"
                className="h-4 w-4 accent-[var(--primary)]"
                checked={events.includes(ev.id)}
                onChange={(e) => setEvents((prev) => (e.target.checked ? [...prev, ev.id] : prev.filter((x) => x !== ev.id)))}
              />
              {ev.label}
            </label>
          ))}
        </fieldset>
        {error && <p role="alert" className="text-sm text-negative">{error}</p>}
      </div>
      <div className="mt-6 flex justify-end gap-2">
        <Button type="button" variant="secondary" onClick={onCancel}>Cancel</Button>
        <Button type="submit" disabled={saving || !url.trim()}>{saving ? 'Adding…' : 'Add alert'}</Button>
      </div>
    </form>
  );
}
