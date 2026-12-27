import { useState } from 'react';
import { Link, useSearchParams } from 'react-router-dom';
import { useQuery } from '@tanstack/react-query';
import { api, type ConnectInfo } from '@/lib/api';
import { useApp } from '@/context/AppContext';
import { type Choice, missingChoice, PermissionPicker } from '@/components/agents/PermissionPicker';
import { toAccess, toScopes } from '@/components/agents/permissions';
import { BrandLogo } from '@/components/BrandLogo';
import { Card } from '@/components/ui/badge';
import { Button } from '@/components/ui/button';
import { Field, Select } from '@/components/ui/input';
import { EmptyState, errorMessage, SkeletonRows } from '@/components/ui/page';

/** An app asked to use Traction in someone's name: they say what it may do. */
export function ConnectPage() {
  const [params] = useSearchParams();
  const sealed = params.get('request') ?? '';
  const q = useQuery({ queryKey: ['connect', sealed], queryFn: () => api.getConnect(sealed), retry: false, staleTime: Infinity });

  return (
    <div className="flex min-h-dvh flex-col items-center px-4 py-10">
      <BrandLogo />
      <Card className="mt-8 w-full max-w-lg">
        {q.isError ? (
          <EmptyState
            title="This request can’t be opened"
            description={`${errorMessage(q.error)}. Go back to the app and connect again.`}
            action={<Button asChild variant="secondary"><Link to="/app">Open Traction</Link></Button>}
          />
        ) : !q.data ? (
          <SkeletonRows rows={5} />
        ) : (
          <Consent info={q.data} sealed={sealed} />
        )}
      </Card>
    </div>
  );
}

function Consent({ info, sealed }: { info: ConnectInfo; sealed: string }) {
  const { user, currentOrg } = useApp();
  const { client, organizations, resources, presets } = info;
  const start = organizations.find((o) => o.id === currentOrg?.id) ?? organizations[0];
  const choiceFor = (org: typeof start): Choice => ({ access: toAccess(info.scopes, resources, org?.role ?? 'viewer', false), projects: [], limited: false });
  const [org, setOrg] = useState(start);
  const [choice, setChoice] = useState<Choice>(() => choiceFor(start));
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState('');
  const [done, setDone] = useState<'' | 'allowed' | 'denied'>('');

  const answer = async (allow: boolean) => {
    const missing = allow ? missingChoice(choice) : '';
    setError(missing);
    if (missing) return;
    setBusy(true);
    try {
      const { redirect_to } = await api.answerConnect(
        allow ? { request: sealed, allow, organization_id: org.id, scopes: toScopes(choice.access), project_ids: choice.limited ? choice.projects : [] } : { request: sealed, allow }
      );
      setDone(allow ? 'allowed' : 'denied');
      window.location.assign(redirect_to);
    } catch (e) {
      setError(errorMessage(e));
      setBusy(false);
    }
  };

  // An app outside the browser leaves this page open behind it.
  if (done) {
    return (
      <EmptyState
        title={done === 'allowed' ? `${client.name} is connected` : 'Nothing was connected'}
        description={done === 'allowed' ? 'Go back to the app. You can close this page, and disconnect it at any time in Settings, AI agents.' : 'You can close this page.'}
      />
    );
  }

  const off = org?.policy === 'off';
  return (
    <form onSubmit={(e) => { e.preventDefault(); void answer(true); }}>
      <div className="border-b border-border px-6 py-5">
        <h1 className="text-lg font-semibold [overflow-wrap:anywhere]">Connect {client.name}?</h1>
        <p className="mt-1 text-sm text-muted">
          It will use Traction as you, <span className="text-foreground">{user?.email}</span>, and never beyond your own role.
        </p>
        <p className="mt-3 rounded-lg bg-surface-elevated px-3 py-2 text-xs text-muted [overflow-wrap:anywhere]">
          {client.on_this_computer ? 'The request comes from an app on this computer.' : <>Access goes to <strong className="font-medium text-foreground">{client.returns_to}</strong>.</>}{' '}
          {client.verified_host ? `${client.verified_host} vouches for its name.` : 'An app chooses its own name, so go on only if you just asked for this.'}
        </p>
      </div>
      <div className="space-y-6 px-6 py-5">
        {organizations.length > 1 && (
          <Field label="Organization">
            <Select
              value={org.id}
              onChange={(e) => {
                const next = organizations.find((o) => o.id === e.target.value)!;
                setOrg(next);
                setChoice(choiceFor(next));
              }}
            >
              {organizations.map((o) => <option key={o.id} value={o.id}>{o.name}</option>)}
            </Select>
          </Field>
        )}
        {!org ? (
          <p className="text-sm text-muted">You are in no organization, so there is nothing to connect to.</p>
        ) : off ? (
          <p className="text-sm">{org.name} doesn’t allow AI agents. An admin can change this in Settings, AI agents.</p>
        ) : (
          <>
            {org.policy === 'read_only' && <p className="rounded-lg bg-surface-elevated px-3 py-2 text-xs text-muted">{org.name} lets agents only read for now, whatever you choose here.</p>}
            <PermissionPicker key={org.id} resources={resources} presets={presets} role={org.role} projects={org.projects} value={choice} onChange={(c) => { setChoice(c); setError(''); }} />
          </>
        )}
        {error && <p role="alert" className="rounded-lg bg-negative/10 px-3 py-2.5 text-sm text-negative">{error}</p>}
      </div>
      <div className="flex justify-end gap-2 border-t border-border px-6 py-4">
        <Button variant="secondary" type="button" disabled={busy} onClick={() => answer(false)}>Cancel</Button>
        <Button type="submit" disabled={busy || !org || off}>{busy ? 'Connecting…' : 'Connect'}</Button>
      </div>
    </form>
  );
}
