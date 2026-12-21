import { useState } from 'react';
import { useQuery } from '@tanstack/react-query';
import { Plus, Trash2 } from 'lucide-react';
import { toast } from 'sonner';
import { api, type ManagedProxy } from '@/lib/api';
import { queryClient } from '@/lib/query';
import { useApp } from '@/context/AppContext';
import { CodeBlock } from '@/components/CodeBlock';
import { SectionHead, useCanAdmin } from '@/components/settings/form';
import { Badge, Card } from '@/components/ui/badge';
import { Button } from '@/components/ui/button';
import { useConfirm } from '@/components/ui/confirm';
import { CopyButton } from '@/components/ui/copy-button';
import { Field, Input } from '@/components/ui/input';
import { ErrorState, errorMessage, SkeletonRows, Tabs } from '@/components/ui/page';

type ProxyTemplate = 'nextjs' | 'vercel' | 'cloudflare' | 'nginx' | 'caddy';

const STATUS: Record<ManagedProxy['status'], { label: string; variant: 'positive' | 'negative' | 'warning' }> = {
  active: { label: 'Working', variant: 'positive' },
  waiting_for_dns: { label: 'Waiting for the DNS record', variant: 'warning' },
  error: { label: 'Not working', variant: 'negative' },
};

/** Two ways to load Traction from the site's own address. */
export function ReverseProxySettings() {
  return (
    <div className="space-y-5">
      <p className="text-sm text-muted">
        Ad blockers stop some browsers from sending events, so your numbers come out low. Sending them through your own address avoids most of that.
      </p>
      <PathProxy />
      <SubdomainProxy />
    </div>
  );
}

function PathProxy() {
  const { currentProject } = useApp();
  const [prefix, setPrefix] = useState('/_t');
  const [template, setTemplate] = useState<ProxyTemplate>('nextjs');
  const origin = window.location.origin;
  const clean = '/' + (prefix.trim().replace(/^\/+/, '').replace(/\/+$/, '') || '_t');
  const templates = forwarding(clean, origin);
  const active = templates[template];

  return (
    <Card>
      <SectionHead
        title={<>A path on your site <Badge variant="positive" className="ml-1.5 align-middle">Recommended</Badge></>}
        description="Your site passes the requests on, so to a blocker they look like any other request to it."
      />
      <div className="space-y-5 px-5 pb-5">
        <Field label="Path" hint="Any path your site doesn’t use. Avoid words like “analytics” or “track”, which blockers look for." className="max-w-sm">
          <Input value={prefix} onChange={(e) => setPrefix(e.target.value)} placeholder="/_t" />
        </Field>
        <div>
          <p className="mb-2.5 text-sm">1. Forward <code>{clean}/*</code> to this server.</p>
          <Tabs label="Where your site runs" value={template} onChange={setTemplate} tabs={(Object.keys(templates) as ProxyTemplate[]).map((t) => ({ value: t, label: templates[t].label }))} />
          <CodeBlock code={active.code} file={active.filename} className="mt-4" />
        </div>
        <div>
          <p className="mb-2.5 text-sm">2. Load the script from that path, in place of the one you have.</p>
          <CodeBlock
            wrap
            file="HTML"
            code={`<script defer src="${clean}/t.js" data-key="${currentProject?.public_write_key ?? 'YOUR_PUBLIC_KEY'}" data-api="${clean}"></script>`}
          />
        </div>
      </div>
    </Card>
  );
}

function SubdomainProxy() {
  const { currentOrg, currentProject, selfHosted } = useApp();
  const confirm = useConfirm();
  const canAdmin = useCanAdmin();
  const orgId = currentOrg?.id ?? '';
  const key = ['org', orgId, 'proxies'];
  const q = useQuery({ queryKey: key, queryFn: () => api.listProxies(orgId), enabled: orgId !== '' });
  const [domain, setDomain] = useState('');
  const [error, setError] = useState('');
  const [busy, setBusy] = useState('');
  const refresh = () => queryClient.invalidateQueries({ queryKey: key });
  const proxies = q.data?.proxies ?? [];
  const limit = selfHosted ? 0 : (q.data?.proxy_limit ?? 0);
  const full = limit > 0 && proxies.length >= limit;

  const check = async (p: ManagedProxy) => {
    setBusy(p.id);
    try {
      const { verification } = await api.verifyProxy(orgId, p.id);
      if (verification.verified) toast.success(`${p.domain} is working`);
      else toast.error(verification.message);
      await refresh();
    } catch (e) {
      toast.error(errorMessage(e));
    } finally {
      setBusy('');
    }
  };

  const remove = async (p: ManagedProxy) => {
    if (!(await confirm({ title: `Remove ${p.domain}?`, description: 'Pages that load the script from it stop sending events.', action: 'Remove subdomain' }))) return;
    try {
      await api.deleteProxy(orgId, p.id);
      await refresh();
      toast.success(`${p.domain} was removed`);
    } catch (e) {
      toast.error(errorMessage(e));
    }
  };

  return (
    <Card>
      <SectionHead
        title="A subdomain"
        description="Quicker to set up: one DNS record and no change to your site’s server. Blockers that look the record up, such as uBlock Origin in Firefox and AdGuard DNS, can still stop it."
      />
      {canAdmin && (
        <form
          className="px-5 pb-5"
          onSubmit={async (e) => {
            e.preventDefault();
            setBusy('new');
            setError('');
            try {
              await api.createProxy(orgId, domain.trim());
              await refresh();
              setDomain('');
              toast.success('Subdomain added. Now create its DNS record.');
            } catch (err) {
              setError(errorMessage(err));
            } finally {
              setBusy('');
            }
          }}
        >
          <div className="flex flex-wrap items-end gap-3">
            <Field label="Subdomain" className="min-w-0 flex-1 basis-56">
              <Input value={domain} onChange={(e) => setDomain(e.target.value)} placeholder="e.yourdomain.com" required disabled={full} />
            </Field>
            <Button type="submit" variant="secondary" disabled={full || busy === 'new' || !domain.trim()}>
              <Plus className="h-4 w-4" /> {busy === 'new' ? 'Adding…' : 'Add subdomain'}
            </Button>
          </div>
          {error && <p role="alert" className="mt-2 text-sm text-negative">{error}</p>}
          {limit > 0 && <p className="mt-2 text-xs text-muted">{proxies.length} of {limit} on your plan.</p>}
        </form>
      )}
      {q.isError && !q.data ? (
        <ErrorState error={q.error} onRetry={q.refetch} className="border-t border-border" />
      ) : !q.data ? (
        <SkeletonRows rows={2} className="border-t border-border" />
      ) : (
        proxies.map((p) => (
          <div key={p.id} className="space-y-4 border-t border-border px-5 py-4">
            <div className="flex flex-wrap items-center justify-between gap-2">
              <div className="flex min-w-0 flex-wrap items-center gap-2">
                <span className="font-medium [overflow-wrap:anywhere]">{p.domain}</span>
                <Badge variant={STATUS[p.status]?.variant}>{STATUS[p.status]?.label ?? p.status}</Badge>
              </div>
              {canAdmin && (
                <div className="flex items-center gap-1">
                  <Button variant="secondary" size="sm" disabled={busy === p.id} onClick={() => check(p)}>{busy === p.id ? 'Checking…' : 'Check now'}</Button>
                  <Button variant="ghost" size="icon" title={`Remove ${p.domain}`} onClick={() => remove(p)}><Trash2 className="h-4 w-4" /></Button>
                </div>
              )}
            </div>
            {p.status !== 'active' && (
              <div>
                <p className="mb-2 text-sm">1. Create this record where your domain’s DNS is managed. It can take up to an hour to spread.</p>
                <dl className="grid grid-cols-[auto_minmax(0,1fr)_auto] items-center gap-x-4 gap-y-1 rounded-lg bg-surface-elevated py-2 pl-3.5 pr-1 text-sm">
                  <DnsRow name="Type" value="CNAME" />
                  <DnsRow name="Name" value={p.domain} />
                  <DnsRow name="Value" value={p.target_cname} />
                </dl>
                {p.last_error && <p className="mt-2 text-xs text-warning [overflow-wrap:anywhere]">{p.last_error}</p>}
              </div>
            )}
            <div>
              <p className="mb-2 text-sm">{p.status === 'active' ? 'Load the script from it, in place of the one you have.' : '2. Once it works, load the script from it.'}</p>
              <CodeBlock wrap file="HTML" code={`<script defer src="https://${p.domain}/t.js" data-key="${currentProject?.public_write_key ?? 'YOUR_PUBLIC_KEY'}"></script>`} />
            </div>
          </div>
        ))
      )}
    </Card>
  );
}

function DnsRow({ name, value }: { name: string; value: string }) {
  return (
    <>
      <dt className="text-xs text-muted">{name}</dt>
      <dd className="[overflow-wrap:anywhere]">{value}</dd>
      <CopyButton text={value} label={`Copy ${name.toLowerCase()}`} />
    </>
  );
}

function forwarding(cleanPrefix: string, origin: string): Record<ProxyTemplate, { label: string; filename: string; code: string }> {
  return {
    nextjs: {
      label: 'Next.js',
      filename: 'next.config.ts',
      code: `import type { NextConfig } from 'next';

const nextConfig: NextConfig = {
  async rewrites() {
    return [
      {
        source: '${cleanPrefix}/:path*',
        destination: '${origin}/:path*',
      },
    ];
  },
};

export default nextConfig;`,
    },
    vercel: {
      label: 'Vercel',
      filename: 'vercel.json',
      code: `{
  "rewrites": [
    {
      "source": "${cleanPrefix}/:path*",
      "destination": "${origin}/:path*"
    }
  ]
}`,
    },
    cloudflare: {
      label: 'Cloudflare Workers',
      filename: 'worker.ts',
      code: `export default {
  async fetch(request: Request): Promise<Response> {
    const url = new URL(request.url);
    if (url.pathname.startsWith('${cleanPrefix}/')) {
      const target = new URL(url.pathname.slice('${cleanPrefix}'.length) + url.search, '${origin}');
      const proxied = new Request(target.toString(), request);
      return fetch(proxied);
    }
    return fetch(request);
  },
};`,
    },
    nginx: {
      label: 'Nginx',
      filename: 'nginx.conf',
      code: `location ${cleanPrefix}/ {
    proxy_pass ${origin}/;
    proxy_ssl_server_name on;
    proxy_set_header Host ${new URL(origin).host};
    proxy_set_header X-Forwarded-For $proxy_add_x_forwarded_for;
    proxy_set_header X-Real-IP $remote_addr;
}`,
    },
    caddy: {
      label: 'Caddy',
      filename: 'Caddyfile',
      code: `handle_path ${cleanPrefix}/* {
    reverse_proxy ${origin} {
        header_up Host ${new URL(origin).host}
    }
}`,
    },
  };
}
