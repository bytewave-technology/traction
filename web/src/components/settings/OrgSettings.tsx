import { useState } from 'react';
import { useQuery } from '@tanstack/react-query';
import { Check, ExternalLink, Trash2 } from 'lucide-react';
import { toast } from 'sonner';
import { api, type OrganizationMember } from '@/lib/api';
import { queryClient } from '@/lib/query';
import { cn, formatDate, formatNumber } from '@/lib/utils';
import { useApp } from '@/context/AppContext';
import { Badge, Card } from '@/components/ui/badge';
import { Button } from '@/components/ui/button';
import { useConfirm } from '@/components/ui/confirm';
import { CopyButton } from '@/components/ui/copy-button';
import { Field, Input, Select } from '@/components/ui/input';
import { ErrorState, errorMessage, Segmented, SkeletonRows } from '@/components/ui/page';
import { SectionHead, useCanAdmin } from './form';

type Role = OrganizationMember['role'];
const ROLES: Record<Role, { name: string; can: string }> = {
  owner: { name: 'Owner', can: 'Everything, including billing, backups and deleting projects' },
  admin: { name: 'Admin', can: 'Change settings, keys, alerts and members' },
  member: { name: 'Member', can: 'Create and change flags, experiments, surveys and dashboards' },
  viewer: { name: 'Viewer', can: 'Look, but not change anything' },
};

export function MemberSettings() {
  const { currentOrg, user } = useApp();
  const confirm = useConfirm();
  const canAdmin = useCanAdmin();
  const orgId = currentOrg?.id ?? '';
  const key = ['org', orgId, 'members'];
  const q = useQuery({ queryKey: key, queryFn: () => api.listMembers(orgId), enabled: orgId !== '' });
  const [email, setEmail] = useState('');
  const [role, setRole] = useState<Role>('member');
  const [error, setError] = useState('');
  const [adding, setAdding] = useState(false);
  const roles = (Object.keys(ROLES) as Role[]).filter((r) => r !== 'owner' || currentOrg?.role === 'owner');

  const changeRole = async (m: OrganizationMember, next: Role) => {
    try {
      queryClient.setQueryData(key, await api.addMember(orgId, m.email, next));
      toast.success(`${m.name || m.email} is now ${next === 'admin' || next === 'owner' ? 'an' : 'a'} ${next}`);
    } catch (e) {
      toast.error(errorMessage(e));
    }
  };

  const remove = async (m: OrganizationMember) => {
    const who = m.name || m.email;
    if (!(await confirm({ title: `Remove ${who}?`, description: `They lose access to every project of ${currentOrg?.name}. You can add them again later.`, action: 'Remove member' }))) return;
    try {
      await api.removeMember(orgId, m.user_id);
      await queryClient.invalidateQueries({ queryKey: key });
      toast.success(`${who} was removed`);
    } catch (e) {
      toast.error(errorMessage(e));
    }
  };

  return (
    <div className="space-y-5">
      <Card>
        <SectionHead title="Members" description={`People who can open the projects of ${currentOrg?.name}.`} />
        <div className="border-t border-border">
          {q.isError && !q.data ? (
            <ErrorState error={q.error} onRetry={q.refetch} />
          ) : !q.data ? (
            <SkeletonRows rows={3} />
          ) : (
            <ul className="divide-y divide-border">
              {q.data.members.map((m) => {
                const fixed = !canAdmin || m.user_id === currentOrg?.owner_id || (m.role === 'owner' && currentOrg?.role !== 'owner');
                return (
                  <li key={m.user_id} className="flex flex-wrap items-center gap-x-4 gap-y-2 px-5 py-3">
                    <div className="min-w-0 flex-1 basis-48">
                      <div className="truncate font-medium">
                        {m.name || m.email}
                        {m.user_id === user?.id && <span className="font-normal text-muted"> (you)</span>}
                      </div>
                      <div className="truncate text-xs text-muted">{m.email}</div>
                    </div>
                    {fixed ? (
                      <Badge>{ROLES[m.role].name}</Badge>
                    ) : (
                      <div className="flex items-center gap-1">
                        <Select aria-label={`Role of ${m.name || m.email}`} value={m.role} onChange={(e) => changeRole(m, e.target.value as Role)} className="w-32">
                          {roles.map((r) => <option key={r} value={r}>{ROLES[r].name}</option>)}
                        </Select>
                        <Button variant="ghost" size="icon" title={`Remove ${m.name || m.email}`} onClick={() => remove(m)}><Trash2 className="h-4 w-4" /></Button>
                      </div>
                    )}
                  </li>
                );
              })}
            </ul>
          )}
        </div>
      </Card>

      {canAdmin && (
        <Card>
          <SectionHead title="Add someone" description="They need an account on this server first. Send them this link, and add them once they have signed up." />
          <div className="px-5 pb-5">
            <div className="mb-4 flex h-9 items-center rounded-lg border border-border bg-surface-elevated pl-3 pr-1 text-sm">
              <span className="min-w-0 flex-1 truncate">{window.location.origin}/signup</span>
              <CopyButton text={`${window.location.origin}/signup`} label="Copy link" showText />
            </div>
            <form
              className="flex flex-wrap items-end gap-3"
              onSubmit={async (e) => {
                e.preventDefault();
                setError('');
                setAdding(true);
                try {
                  queryClient.setQueryData(key, await api.addMember(orgId, email.trim(), role));
                  toast.success(`${email.trim()} can now open these projects`);
                  setEmail('');
                } catch (err) {
                  setError((err as { status?: number }).status === 404 ? 'Nobody has signed up with this email yet.' : errorMessage(err));
                } finally {
                  setAdding(false);
                }
              }}
            >
              <Field label="Email" className="min-w-0 flex-1 basis-56">
                <Input type="email" value={email} onChange={(e) => setEmail(e.target.value)} placeholder="teammate@company.com" required />
              </Field>
              <Field label="Role" className="w-32">
                <Select value={role} onChange={(e) => setRole(e.target.value as Role)}>
                  {roles.map((r) => <option key={r} value={r}>{ROLES[r].name}</option>)}
                </Select>
              </Field>
              <Button type="submit" disabled={adding || !email.trim()}>Add member</Button>
            </form>
            {error ? <p role="alert" className="mt-2 text-sm text-negative">{error}</p> : <p className="mt-2 text-xs text-muted">{ROLES[role].name}: {ROLES[role].can.toLowerCase()}.</p>}
          </div>
        </Card>
      )}
    </div>
  );
}

export function PlanSettings() {
  const { currentOrg, selfHosted, stripeConfigured } = useApp();
  const canAdmin = useCanAdmin();
  const orgId = currentOrg?.id ?? '';
  const usage = useQuery({ queryKey: ['org', orgId, 'usage'], queryFn: () => api.getOrgUsage(orgId), enabled: orgId !== '' });
  const plans = useQuery({ queryKey: ['plans'], queryFn: () => api.listPlans(), enabled: !selfHosted || stripeConfigured });
  const [interval, setBillingInterval] = useState<'monthly' | 'yearly'>('monthly');
  const [busy, setBusy] = useState('');
  if (!currentOrg) return null;

  const leave = async (id: string, open: () => Promise<{ url: string }>) => {
    setBusy(id);
    try {
      const { url } = await open();
      if (url) window.location.href = url;
    } catch (e) {
      toast.error(errorMessage(e));
      setBusy('');
    }
  };

  const u = usage.data;
  const month = u && new Date(`${u.usage.year_month}-01T00:00:00Z`).toLocaleDateString('en-US', { month: 'long', year: 'numeric', timeZone: 'UTC' });

  return (
    <div className="space-y-5">
      <Card>
        <SectionHead
          title={month ? `Usage in ${month}` : 'Usage'}
          description={selfHosted ? 'You run this server, so nothing here is limited.' : `${currentOrg.name} is on the ${currentOrg.plan_tier} plan. Counts start again each month.`}
          action={
            currentOrg.stripe_customer_id && canAdmin ? (
              <Button variant="secondary" size="sm" disabled={busy === 'portal'} onClick={() => leave('portal', () => api.createPortal(orgId))}>
                Invoices and payment <ExternalLink className="h-3.5 w-3.5" />
              </Button>
            ) : undefined
          }
        />
        <div className="px-5 pb-5">
          {usage.isError && !u ? (
            <ErrorState error={usage.error} onRetry={usage.refetch} />
          ) : !u ? (
            <SkeletonRows rows={2} className="p-0" />
          ) : (
            <div className="grid gap-5 sm:grid-cols-3">
              <Meter name="Events" used={u.usage.events_count} limit={selfHosted ? 0 : u.organization.monthly_event_limit} />
              <Meter name="Session replays" used={u.usage.replays_count} limit={selfHosted ? 0 : u.organization.monthly_replay_limit} />
              <Meter name="Projects" used={u.project_count} limit={selfHosted ? 0 : u.project_limit} />
            </div>
          )}
        </div>
      </Card>

      {plans.data && (
        <Card>
          <SectionHead
            title="Plans"
            description={stripeConfigured ? 'Prices in US dollars.' : 'Payments are not set up on this server, so plans can’t be changed here. Set STRIPE_SECRET_KEY to turn them on.'}
            action={
              <Segmented
                label="Billing period"
                value={interval}
                onChange={setBillingInterval}
                options={[{ value: 'monthly', label: 'Monthly' }, { value: 'yearly', label: 'Yearly, 20% off' }]}
              />
            }
          />
          <ul className="divide-y divide-border border-t border-border">
            {plans.data.plans.map((p) => {
              const current = currentOrg.plan_tier === p.id;
              const price = interval === 'yearly' ? p.price_yearly : p.price_monthly;
              return (
                <li key={p.id} className="flex flex-wrap items-start gap-x-6 gap-y-3 px-5 py-4">
                  <div className="w-32">
                    <div className="font-semibold">{p.name}</div>
                    <div className="mt-0.5 text-sm text-muted">{price < 0 ? 'Custom price' : <><span className="font-medium tabular-nums text-foreground">${price}</span> a month</>}</div>
                  </div>
                  <ul className="min-w-0 flex-1 basis-60 gap-x-6 text-xs text-muted sm:columns-2">
                    {p.features.map((f) => (
                      <li key={f} className="flex break-inside-avoid items-start gap-1.5 py-0.5"><Check className="mt-0.5 h-3.5 w-3.5 shrink-0 text-positive" aria-hidden="true" />{f}</li>
                    ))}
                  </ul>
                  <div className="w-32 text-right">
                    {current ? (
                      <Badge variant="primary">Your plan</Badge>
                    ) : p.id === 'enterprise' ? (
                      <Button variant="secondary" size="sm" asChild><a href="mailto:sales@traction.dev?subject=Traction%20Enterprise">Contact sales</a></Button>
                    ) : p.id !== 'free' && canAdmin ? (
                      <Button size="sm" disabled={!stripeConfigured || busy === p.id} onClick={() => leave(p.id, () => api.createCheckout(orgId, p.id, interval))}>
                        {busy === p.id ? 'Opening…' : `Choose ${p.name}`}
                      </Button>
                    ) : null}
                  </div>
                </li>
              );
            })}
          </ul>
        </Card>
      )}
    </div>
  );
}

function Meter({ name, used, limit }: { name: string; used: number; limit: number }) {
  const pct = limit > 0 ? Math.min(100, (used / limit) * 100) : 0;
  return (
    <div>
      <div className="text-xs text-muted">{name}</div>
      <div className="mt-0.5 text-lg font-semibold tabular-nums">
        {formatNumber(used)}
        {limit > 0 && <span className="text-sm font-normal text-muted"> of {formatNumber(limit)}</span>}
      </div>
      {limit > 0 && (
        <>
          <div className="mt-2 h-1.5 overflow-hidden rounded-full bg-secondary" role="meter" aria-label={`${name} used`} aria-valuemin={0} aria-valuemax={limit} aria-valuenow={used}>
            <div className={cn('h-full rounded-full', pct >= 90 ? 'bg-negative' : 'bg-primary')} style={{ width: `${pct}%` }} />
          </div>
          {pct >= 90 && <p className="mt-1.5 text-xs text-negative">{pct >= 100 ? 'The limit is reached.' : 'Almost at the limit.'}</p>}
        </>
      )}
    </div>
  );
}

export function MaintenanceSettings() {
  const { currentOrg } = useApp();
  const confirm = useConfirm();
  const [busy, setBusy] = useState('');
  const [backup, setBackup] = useState('');
  if (!currentOrg) return null;
  const owner = currentOrg.role === 'owner';

  const run = async (id: string, work: () => Promise<void>) => {
    setBusy(id);
    try {
      await work();
    } catch (e) {
      toast.error(errorMessage(e));
    } finally {
      setBusy('');
    }
  };

  return (
    <Card>
      <SectionHead title="Backup and cleanup" description="These act on the whole server, with every organization and project on it. Only owners can run them." />
      <div className="divide-y divide-border border-t border-border">
        <div className="flex flex-wrap items-start justify-between gap-3 px-5 py-4">
          <div className="min-w-0 flex-1 basis-64">
            <div className="font-medium">Back up the database</div>
            <p className="mt-0.5 text-xs text-muted">Copies the database to a file next to it, while the server keeps running. Replay recordings are separate files and are not included.</p>
            {backup && (
              <div className="mt-2 flex items-center gap-1 rounded-lg bg-surface-elevated pl-3 pr-1 text-xs">
                <code className="min-w-0 flex-1 py-2 [overflow-wrap:anywhere]">{backup}</code>
                <CopyButton text={backup} label="Copy path" />
              </div>
            )}
          </div>
          <Button
            variant="secondary"
            size="sm"
            disabled={!owner || busy !== ''}
            onClick={() =>
              run('backup', async () => {
                setBackup((await api.backupNow(currentOrg.id)).path);
                toast.success('Backup created');
              })
            }
          >
            {busy === 'backup' ? 'Backing up…' : 'Back up now'}
          </Button>
        </div>
        <div className="flex flex-wrap items-start justify-between gap-3 px-5 py-4">
          <div className="min-w-0 flex-1 basis-64">
            <div className="font-medium">Delete old data now</div>
            <p className="mt-0.5 text-xs text-muted">Happens by itself once a day. Each project keeps its data for the days set under Data and privacy.</p>
          </div>
          <Button
            variant="destructive"
            size="sm"
            disabled={!owner || busy !== ''}
            onClick={async () => {
              if (!(await confirm({ title: 'Delete old data now?', description: 'Events, errors and replays older than each project keeps are deleted for good.', action: 'Delete old data' }))) return;
              run('prune', async () => {
                const r = await api.pruneNow(currentOrg.id);
                const { events_deleted: ev, replays_deleted: rep } = r;
                toast.success(ev + rep === 0 ? 'Nothing was old enough to delete' : `Deleted ${formatNumber(ev)} events and ${formatNumber(rep)} replays`);
              });
            }}
          >
            {busy === 'prune' ? 'Deleting…' : 'Delete old data'}
          </Button>
        </div>
      </div>
      <p className="border-t border-border px-5 py-3 text-xs text-subtle">Organization created {formatDate(currentOrg.created_at)}, id <code>{currentOrg.id}</code></p>
    </Card>
  );
}
