import { useState } from 'react';
import { useInfiniteQuery, useQuery } from '@tanstack/react-query';
import { Plus } from 'lucide-react';
import { toast } from 'sonner';
import { type Agent, type AgentActivity, type AgentPolicy, type AgentsInfo, api } from '@/lib/api';
import { queryClient } from '@/lib/query';
import { formatDate, formatDateTime, formatRelativeTime } from '@/lib/utils';
import { useApp } from '@/context/AppContext';
import { type Choice, missingChoice, PermissionPicker } from '@/components/agents/PermissionPicker';
import { describeScopes, toAccess, toScopes } from '@/components/agents/permissions';
import { CodeBlock } from '@/components/CodeBlock';
import { Badge, Card } from '@/components/ui/badge';
import { Button } from '@/components/ui/button';
import { useConfirm } from '@/components/ui/confirm';
import { Dialog, DialogContent, DialogDescription, DialogHeader, DialogTitle } from '@/components/ui/dialog';
import { Field, Input, Select } from '@/components/ui/input';
import { EmptyState, ErrorState, errorMessage, Segmented, SkeletonRows } from '@/components/ui/page';
import { SectionHead, ToggleRow, useCanAdmin } from './form';

type Client = 'claude-code' | 'claude' | 'cursor' | 'vscode' | 'codex' | 'other';
const CLIENTS: { value: Client; label: string }[] = [
  { value: 'claude-code', label: 'Claude Code' },
  { value: 'claude', label: 'Claude' },
  { value: 'cursor', label: 'Cursor' },
  { value: 'vscode', label: 'VS Code' },
  { value: 'codex', label: 'Codex' },
  { value: 'other', label: 'Other' },
];

function steps(client: Client, url: string): { text: string; code: string; file?: string } {
  const json = (v: unknown) => JSON.stringify(v, null, 2);
  switch (client) {
    case 'claude-code':
      return { text: 'Run this, then type /mcp in Claude Code and choose traction to sign in.', file: 'Terminal', code: `claude mcp add --transport http traction ${url} -s user` };
    case 'claude':
      return { text: 'In Claude, open Settings, Connectors, Add custom connector, and paste this address. Claude has to reach it over the internet, with HTTPS.', file: 'Address', code: url };
    case 'cursor':
      return { text: 'Add this to the file, then open Cursor’s MCP settings to sign in.', file: '~/.cursor/mcp.json', code: json({ mcpServers: { traction: { url } } }) };
    case 'vscode':
      return { text: 'Add this file to your project and start the server from it. VS Code opens the browser to sign in.', file: '.vscode/mcp.json', code: json({ servers: { traction: { type: 'http', url } } }) };
    case 'codex':
      return { text: 'Run this. Codex opens the browser to sign in.', file: 'Terminal', code: `codex mcp add traction --url ${url}` };
    case 'other':
      return { text: 'Any app that speaks MCP over HTTP can use this address and sign in through the browser. One that can’t sign in takes a token, below.', file: 'Address', code: url };
  }
}

/** AI agents: how to connect one, what each may do, and what they did. */
export function AgentSettings() {
  const { currentOrg } = useApp();
  const orgId = currentOrg?.id ?? '';
  const q = useQuery({ queryKey: ['org', orgId, 'agents'], queryFn: () => api.listAgents(orgId), enabled: orgId !== '' });
  if (q.isError && !q.data) return <Card><ErrorState error={q.error} onRetry={q.refetch} /></Card>;
  if (!q.data) return <Card><SkeletonRows rows={5} /></Card>;
  return (
    <div className="space-y-5">
      {q.data.policy === 'off' ? <Card><SectionHead title="AI agents are off" description={`Nothing can connect to ${currentOrg?.name}. What was connected works again when an admin turns them on.`} /></Card> : <Connect url={q.data.url} />}
      <Connections info={q.data} orgId={orgId} />
      <Activity orgId={orgId} />
      <Policy info={q.data} orgId={orgId} />
    </div>
  );
}

function Connect({ url }: { url: string }) {
  const [client, setClient] = useState<Client>('claude-code');
  const s = steps(client, url);
  return (
    <Card>
      <SectionHead title="Connect an AI agent" description="Ask about your data, launch flags, read experiments and fix errors from the assistant you already use. It works in your name, and you choose what it may do." />
      <div className="space-y-3 px-5 pb-5">
        <Segmented label="App" value={client} onChange={setClient} options={CLIENTS} className="flex-wrap" />
        <p className="text-sm text-muted">{s.text}</p>
        <CodeBlock code={s.code} file={s.file} wrap />
        <p className="text-xs text-muted">
          To hold a connection to reading, add <code>?readonly=true</code> to the address. If the app gets slow with many tools, add <code>?mode=compact</code>.
        </p>
      </div>
    </Card>
  );
}

function Connections({ info, orgId }: { info: AgentsInfo; orgId: string }) {
  const { user, projects } = useApp();
  const confirm = useConfirm();
  const [creating, setCreating] = useState(false);

  const revoke = async (a: Agent) => {
    if (!(await confirm({ title: `Disconnect ${a.name}?`, description: 'It stops working at once. To use it again, connect it again.', action: 'Disconnect' }))) return;
    try {
      await api.revokeAgent(orgId, a.id);
      await queryClient.invalidateQueries({ queryKey: ['org', orgId, 'agents'] });
      toast.success(`${a.name} was disconnected`);
    } catch (e) {
      toast.error(errorMessage(e));
    }
  };
  const where = (a: Agent) => {
    if (!a.project_ids?.length) return 'all projects';
    const names = a.project_ids.map((id) => projects.find((p) => p.id === id)?.name).filter(Boolean);
    return names.length && names.length <= 2 ? names.join(' and ') : `${a.project_ids.length} projects`;
  };

  return (
    <Card>
      <SectionHead
        title="Connected agents"
        description="Apps that signed in, and tokens for scripts and apps that can’t."
        action={info.policy !== 'off' && <Button size="sm" variant="secondary" onClick={() => setCreating(true)}><Plus className="h-4 w-4" /> Create token</Button>}
      />
      <div className="border-t border-border">
        {!info.agents.length ? (
          <EmptyState title="No agents yet" description="They show up here once connected." className="py-10" />
        ) : (
          <ul className="divide-y divide-border">
            {info.agents.map((a) => (
              <li key={a.id} className="flex flex-wrap items-center gap-x-4 gap-y-2 px-5 py-3.5">
                <div className="min-w-0 flex-1 basis-56">
                  <div className="flex flex-wrap items-center gap-2">
                    <span className="font-medium [overflow-wrap:anywhere]">{a.name}</span>
                    {a.kind === 'token' && <Badge>Token …{a.token_hint}</Badge>}
                  </div>
                  <p className="mt-0.5 text-xs text-muted" title={a.scopes.join('\n')}>
                    {describeScopes(a.scopes, info.presets)}, {where(a)}
                    {a.user_id !== user?.id && `, as ${a.user_name || a.user_email}`}
                  </p>
                  <p className="text-xs text-subtle">
                    {a.last_used_at ? `Last used ${formatRelativeTime(a.last_used_at)}` : 'Never used'}
                    {a.kind === 'token' && (a.expires_at ? `, expires ${formatDate(a.expires_at)}` : ', never expires')}
                  </p>
                </div>
                <Button variant="ghost" size="sm" onClick={() => revoke(a)}>Disconnect</Button>
              </li>
            ))}
          </ul>
        )}
      </div>
      <Dialog open={creating} onOpenChange={setCreating}>
        <DialogContent>{creating && <CreateToken info={info} orgId={orgId} onDone={() => setCreating(false)} />}</DialogContent>
      </Dialog>
    </Card>
  );
}

function CreateToken({ info, orgId, onDone }: { info: AgentsInfo; orgId: string; onDone: () => void }) {
  const { projects } = useApp();
  const [name, setName] = useState('');
  const [days, setDays] = useState('90');
  const [choice, setChoice] = useState<Choice>({ access: toAccess(info.presets[0].scopes, info.resources, info.role, false), projects: [], limited: false });
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState('');
  const [token, setToken] = useState('');

  if (token) {
    return (
      <>
        <DialogHeader>
          <DialogTitle>Copy your token</DialogTitle>
          <DialogDescription>It is shown only now. Whoever has it can do what you allowed, so keep it like a password.</DialogDescription>
        </DialogHeader>
        <div className="space-y-4">
          <CodeBlock file="Token" code={token} wrap />
          <CodeBlock file="Claude Code" code={`claude mcp add --transport http traction ${info.url} --header "Authorization: Bearer ${token}"`} wrap />
        </div>
        <div className="mt-6 flex justify-end"><Button onClick={onDone}>I copied it</Button></div>
      </>
    );
  }
  return (
    <form
      onSubmit={async (e) => {
        e.preventDefault();
        const missing = missingChoice(choice);
        setError(missing);
        if (missing) return;
        setBusy(true);
        try {
          const res = await api.createAgentToken(orgId, { name: name.trim(), scopes: toScopes(choice.access), project_ids: choice.limited ? choice.projects : [], expires_in_days: Number(days) });
          setToken(res.token);
          void queryClient.invalidateQueries({ queryKey: ['org', orgId, 'agents'] });
        } catch (err) {
          setError(errorMessage(err));
        } finally {
          setBusy(false);
        }
      }}
    >
      <DialogHeader>
        <DialogTitle>Create a token</DialogTitle>
        <DialogDescription>For scripts, CI and apps that can’t sign in through the browser. It works in your name.</DialogDescription>
      </DialogHeader>
      <div className="space-y-6">
        <div className="flex flex-wrap gap-3">
          <Field label="Name" className="min-w-0 flex-1 basis-48"><Input value={name} onChange={(e) => setName(e.target.value)} placeholder="Weekly report" maxLength={80} required autoFocus /></Field>
          <Field label="Expires" className="w-36">
            <Select value={days} onChange={(e) => setDays(e.target.value)}>
              <option value="7">In 7 days</option>
              <option value="30">In 30 days</option>
              <option value="90">In 90 days</option>
              <option value="365">In a year</option>
              <option value="0">Never</option>
            </Select>
          </Field>
        </div>
        <PermissionPicker resources={info.resources} presets={info.presets} role={info.role} projects={projects} value={choice} onChange={(c) => { setChoice(c); setError(''); }} />
        {error && <p role="alert" className="rounded-lg bg-negative/10 px-3 py-2.5 text-sm text-negative">{error}</p>}
      </div>
      <div className="mt-6 flex justify-end gap-2">
        <Button variant="secondary" type="button" onClick={onDone}>Cancel</Button>
        <Button type="submit" disabled={busy || !name.trim()}>{busy ? 'Creating…' : 'Create token'}</Button>
      </div>
    </form>
  );
}

const STATUS: Record<AgentActivity['status'], { label: string; variant: 'default' | 'positive' | 'negative' | 'warning' }> = {
  ok: { label: 'Done', variant: 'positive' },
  error: { label: 'Failed', variant: 'negative' },
  denied: { label: 'Not allowed', variant: 'warning' },
  waiting: { label: 'Asked first', variant: 'default' },
  declined: { label: 'Declined', variant: 'default' },
};
const PAGE = 20;

function Activity({ orgId }: { orgId: string }) {
  const canAdmin = useCanAdmin();
  const [changes, setChanges] = useState(true);
  const q = useInfiniteQuery({
    queryKey: ['org', orgId, 'agent-activity', changes],
    queryFn: ({ pageParam }) => api.listAgentActivity(orgId, { changes, before: pageParam, limit: PAGE }),
    initialPageParam: undefined as string | undefined,
    getNextPageParam: (last) => (last.activity.length === PAGE ? last.activity[PAGE - 1].created_at : undefined),
  });
  const rows = q.data?.pages.flatMap((p) => p.activity) ?? [];
  return (
    <Card>
      <SectionHead title="Activity" description={`Everything ${canAdmin ? 'agents' : 'your agents'} did in the last 90 days.`} />
      <div className="px-5 pb-4"><ToggleRow label="Only changes" checked={changes} onChange={setChanges} /></div>
      <div className="border-t border-border">
        {q.isError && !q.data ? (
          <ErrorState error={q.error} onRetry={q.refetch} />
        ) : !q.data ? (
          <SkeletonRows rows={4} />
        ) : !rows.length ? (
          <EmptyState title={changes ? 'No changes yet' : 'Nothing yet'} description={changes ? 'What agents create, change or delete shows up here.' : undefined} className="py-10" />
        ) : (
          <ul className="divide-y divide-border">
            {rows.map((a) => (
              <li key={a.id}>
                <details className="group">
                  <summary className="flex cursor-pointer list-none flex-wrap items-center gap-x-3 gap-y-1 px-5 py-3 hover:bg-surface-elevated [&::-webkit-details-marker]:hidden">
                    <div className="min-w-0 flex-1 basis-56">
                      <div className="text-sm font-medium first-letter:uppercase">{a.tool.replaceAll('_', ' ')}{a.project_name && <span className="font-normal text-muted"> in {a.project_name}</span>}</div>
                      <p className="truncate text-xs text-muted">{a.grant_name}, as {a.user_email}</p>
                    </div>
                    <Badge variant={STATUS[a.status].variant}>{STATUS[a.status].label}</Badge>
                    <time dateTime={a.created_at} title={formatDateTime(a.created_at)} className="w-16 text-right text-xs text-subtle">{formatRelativeTime(a.created_at)}</time>
                  </summary>
                  <div className="space-y-2 px-5 pb-4">
                    {a.message && <p className="text-xs text-muted [overflow-wrap:anywhere]">{a.message}</p>}
                    <CodeBlock file="Arguments" code={pretty(a.arguments)} wrap />
                  </div>
                </details>
              </li>
            ))}
          </ul>
        )}
        {q.hasNextPage && (
          <div className="border-t border-border p-3 text-center">
            <Button variant="ghost" size="sm" disabled={q.isFetchingNextPage} onClick={() => q.fetchNextPage()}>{q.isFetchingNextPage ? 'Loading…' : 'Show older'}</Button>
          </div>
        )}
      </div>
    </Card>
  );
}

/** Long arguments are stored cut, so they may not be JSON any more. */
function pretty(raw: string): string {
  try {
    return JSON.stringify(JSON.parse(raw), null, 2);
  } catch {
    return raw;
  }
}

const POLICIES: { value: AgentPolicy; label: string; hint: string }[] = [
  { value: 'full', label: 'Allowed', hint: 'Each person chooses what their agents may do, within their own role.' },
  { value: 'read_only', label: 'Read only', hint: 'Agents only read, whatever people allowed them.' },
  { value: 'off', label: 'Off', hint: 'No agent can connect, and the connected ones stop at once.' },
];

function Policy({ info, orgId }: { info: AgentsInfo; orgId: string }) {
  const { currentOrg } = useApp();
  const canAdmin = useCanAdmin();
  const [saving, setSaving] = useState(false);
  const change = async (policy: AgentPolicy) => {
    setSaving(true);
    try {
      await api.setAgentPolicy(orgId, policy);
      await queryClient.invalidateQueries({ queryKey: ['org', orgId, 'agents'] });
      toast.success('Saved');
    } catch (e) {
      toast.error(errorMessage(e));
    } finally {
      setSaving(false);
    }
  };
  return (
    <Card>
      <SectionHead title={`Agents in ${currentOrg?.name}`} description="Holds for everyone’s agents, the ones already connected too." />
      <fieldset disabled={!canAdmin || saving} className="space-y-3 px-5 pb-5">
        {POLICIES.map((p) => (
          <label key={p.value} className="flex cursor-pointer items-start gap-3">
            <input type="radio" name="policy" checked={info.policy === p.value} onChange={() => change(p.value)} className="mt-1 accent-primary" />
            <span>
              <span className="block text-sm font-medium">{p.label}</span>
              <span className="block text-xs text-muted">{p.hint}</span>
            </span>
          </label>
        ))}
        {!canAdmin && <p className="text-xs text-muted">Only owners and admins can change this.</p>}
      </fieldset>
    </Card>
  );
}
