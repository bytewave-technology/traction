import { useCallback, useEffect, useState } from 'react';
import {
  AlertTriangle,
  Check,
  CheckCircle2,
  Copy,
  Globe,
  Plus,
  RefreshCw,
  ShieldCheck,
  Trash2,
} from 'lucide-react';
import { api, type ManagedProxy } from '@/lib/api';
import { useApp } from '@/context/AppContext';
import { Button } from '@/components/ui/button';
import { Input } from '@/components/ui/input';
import { Badge, Card } from '@/components/ui/badge';

type ProxyTemplate = 'nextjs' | 'vercel' | 'cloudflare' | 'nginx' | 'caddy';

export function ReverseProxySettings() {
  const { currentOrg, currentProject, selfHosted } = useApp();
  const [proxies, setProxies] = useState<ManagedProxy[]>([]);
  const [proxyLimit, setProxyLimit] = useState<number>(1);
  const [targetDomain, setTargetDomain] = useState<string>('');
  const [loading, setLoading] = useState(true);

  const [domainInput, setDomainInput] = useState('');
  const [creating, setCreating] = useState(false);
  const [verifyingId, setVerifyingId] = useState('');
  const [error, setError] = useState('');
  const [verifyMsg, setVerifyMsg] = useState<Record<string, { ok: boolean; text: string }>>({});
  const [copiedId, setCopiedId] = useState('');

  // Path-based self-hosted proxy generator
  const [pathPrefix, setPathPrefix] = useState('/_t');
  const [template, setTemplate] = useState<ProxyTemplate>('nextjs');

  const load = useCallback(async () => {
    if (!currentOrg) return;
    setLoading(true);
    try {
      const res = await api.listProxies(currentOrg.id);
      setProxies(res.proxies || []);
      setProxyLimit(res.proxy_limit);
      setTargetDomain(res.target_domain || '');
    } finally {
      setLoading(false);
    }
  }, [currentOrg]);

  useEffect(() => {
    load();
  }, [load]);

  const copyText = async (id: string, val: string) => {
    await navigator.clipboard.writeText(val).catch(() => {});
    setCopiedId(id);
    setTimeout(() => setCopiedId(''), 1600);
  };

  const handleCreate = async (e: React.FormEvent) => {
    e.preventDefault();
    if (!currentOrg || !domainInput.trim()) return;
    setCreating(true);
    setError('');
    try {
      const res = await api.createProxy(currentOrg.id, domainInput.trim());
      setProxies((prev) => [res.proxy, ...prev]);
      setDomainInput('');
    } catch (err) {
      setError(err instanceof Error ? err.message : 'Failed to create managed proxy');
    } finally {
      setCreating(false);
    }
  };

  const handleVerify = async (p: ManagedProxy) => {
    if (!currentOrg) return;
    setVerifyingId(p.id);
    setError('');
    try {
      const res = await api.verifyProxy(currentOrg.id, p.id);
      setProxies((prev) => prev.map((item) => (item.id === p.id ? res.proxy : item)));
      setVerifyMsg((prev) => ({
        ...prev,
        [p.id]: { ok: res.verification.verified, text: res.verification.message },
      }));
    } catch (err) {
      setError(err instanceof Error ? err.message : 'DNS verification failed');
    } finally {
      setVerifyingId('');
    }
  };

  const handleDelete = async (p: ManagedProxy) => {
    if (!currentOrg) return;
    if (!window.confirm(`Remove managed reverse proxy "${p.domain}"?`)) return;
    await api.deleteProxy(currentOrg.id, p.id);
    setProxies((prev) => prev.filter((item) => item.id !== p.id));
  };

  if (!currentOrg) return null;

  const origin = window.location.origin;
  const cleanPrefix =
    '/' +
    (pathPrefix.trim().replace(/^\/+/, '').replace(/\/+$/, '') || '_t');
  const pubKey = currentProject?.public_write_key || 'pk_your_public_write_key';

  const pathSnippet = `<script defer src="${cleanPrefix}/t.js" data-key="${pubKey}" data-api="${cleanPrefix}"></script>`;

  const configSnippets: Record<ProxyTemplate, { label: string; filename: string; code: string }> = {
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

  const activeTemplate = configSnippets[template];

  return (
    <div className="space-y-5">
      {/* Managed Reverse Proxy Section */}
      <Card className="p-5 space-y-4">
        <div className="flex flex-wrap items-start justify-between gap-3">
          <div>
            <div className="flex items-center gap-2">
              <Globe className="h-4 w-4 text-primary" />
              <h2 className="text-xs font-semibold text-foreground">Managed Reverse Proxy</h2>
              <Badge className="font-mono tabular-nums">
                {proxies.length} / {selfHosted || proxyLimit === 0 ? '∞' : proxyLimit}
              </Badge>
            </div>
            <p className="mt-1 text-[11px] text-muted">
              Route Traction SDK, event batches (<code className="font-mono">/e</code>), feature
              flags (<code className="font-mono">/f</code>), and replays (
              <code className="font-mono">/r</code>) through your own subdomain. Dashboard and admin
              API routes are automatically blocked on proxy hosts.
            </p>
          </div>
        </div>

        {/* PostHog-style transparent blocker callout */}
        <div className="flex items-start gap-2.5 rounded-lg border border-warning/30 bg-warning/10 p-3.5 text-xs text-warning">
          <AlertTriangle className="mt-0.5 h-4 w-4 shrink-0" />
          <p className="leading-relaxed">
            Some blockers can still block a managed proxy. Each managed proxy uses a DNS record that
            points to a Traction domain, and blockers that check this record block the proxy too.
            Examples are uBlock Origin on Firefox and DNS-level blockers such as AdGuard DNS. For
            the most reliable tracking, run a proxy on a path of your own site below.
          </p>
        </div>

        {/* Create Proxy Form */}
        <form onSubmit={handleCreate} className="flex flex-wrap items-center gap-2">
          <Input
            value={domainInput}
            onChange={(e) => setDomainInput(e.target.value)}
            placeholder="e.yourdomain.com (avoid words like analytics or track)"
            className="flex-1 min-w-[240px] font-mono"
            required
          />
          <Button type="submit" size="sm" disabled={creating || !domainInput.trim()}>
            <Plus className="h-3.5 w-3.5" />
            {creating ? 'Adding...' : 'Add Managed Proxy'}
          </Button>
        </form>
        {error && <p className="text-xs text-negative">{error}</p>}

        {/* Configured Managed Proxies List */}
        {loading ? (
          <div className="py-6 text-center text-xs text-subtle">Loading proxies...</div>
        ) : proxies.length === 0 ? (
          <div className="rounded-md border border-dashed border-border bg-background p-6 text-center text-xs text-muted">
            No managed reverse proxies configured yet. Add a neutral subdomain like{' '}
            <code className="font-mono text-foreground">e.yourdomain.com</code> to point a{' '}
            <code className="font-mono text-foreground">CNAME</code> to{' '}
            <code className="font-mono text-primary">{targetDomain || new URL(origin).host}</code>.
          </div>
        ) : (
          <div className="space-y-3">
            {proxies.map((p) => {
              const feedback = verifyMsg[p.id];
              const proxySnippet = `<script defer src="https://${p.domain}/t.js" data-key="${pubKey}"></script>`;
              return (
                <div
                  key={p.id}
                  className="rounded-lg border border-border bg-background p-4 space-y-3"
                >
                  <div className="flex flex-wrap items-center justify-between gap-2">
                    <div className="flex flex-wrap items-center gap-2">
                      <code className="font-mono text-xs font-semibold text-foreground">
                        {p.domain}
                      </code>
                      <Badge
                        variant={
                          p.status === 'active'
                            ? 'positive'
                            : p.status === 'error'
                              ? 'negative'
                              : 'warning'
                        }
                      >
                        {p.status === 'active'
                          ? 'Active'
                          : p.status === 'error'
                            ? 'DNS Error'
                            : 'Waiting for DNS'}
                      </Badge>
                    </div>
                    <div className="flex items-center gap-1.5">
                      <Button
                        variant="secondary"
                        size="sm"
                        onClick={() => handleVerify(p)}
                        disabled={verifyingId === p.id}
                      >
                        <RefreshCw
                          className={`h-3 w-3 ${verifyingId === p.id ? 'animate-spin' : ''}`}
                        />
                        {verifyingId === p.id ? 'Checking...' : 'Verify DNS'}
                      </Button>
                      <Button
                        variant="ghost"
                        size="icon"
                        onClick={() => handleDelete(p)}
                        title="Delete proxy"
                      >
                        <Trash2 className="h-3.5 w-3.5 text-muted hover:text-negative" />
                      </Button>
                    </div>
                  </div>

                  {/* DNS Record Instruction */}
                  <div className="overflow-x-auto rounded-md border border-border bg-surface">
                    <table className="w-full text-left font-mono text-[11px]">
                      <thead className="border-b border-border bg-surface-elevated text-[10px] text-muted">
                        <tr>
                          <th className="px-3 py-1.5 font-medium">Type</th>
                          <th className="px-3 py-1.5 font-medium">Name / Host</th>
                          <th className="px-3 py-1.5 font-medium">Target / Value</th>
                          <th className="px-3 py-1.5 text-right font-medium">Copy</th>
                        </tr>
                      </thead>
                      <tbody>
                        <tr>
                          <td className="px-3 py-2 text-primary">CNAME</td>
                          <td className="px-3 py-2 text-foreground">{p.domain}</td>
                          <td className="px-3 py-2 text-foreground">{p.target_cname}</td>
                          <td className="px-3 py-2 text-right">
                            <button
                              type="button"
                              onClick={() => copyText(`cname-${p.id}`, p.target_cname)}
                              className="inline-flex items-center gap-1 text-muted hover:text-foreground"
                            >
                              {copiedId === `cname-${p.id}` ? (
                                <Check className="h-3 w-3 text-positive" />
                              ) : (
                                <Copy className="h-3 w-3" />
                              )}
                              Copy
                            </button>
                          </td>
                        </tr>
                      </tbody>
                    </table>
                  </div>

                  {(feedback || p.last_error) && (
                    <div
                      className={`text-[11px] ${
                        feedback?.ok ? 'text-positive' : 'text-warning'
                      }`}
                    >
                      {feedback ? feedback.text : p.last_error}
                    </div>
                  )}

                  {/* SDK Snippet for this Proxy */}
                  <div className="space-y-1">
                    <div className="flex items-center justify-between text-[11px] text-muted">
                      <span>Install snippet via your managed proxy</span>
                      <button
                        type="button"
                        onClick={() => copyText(`snip-${p.id}`, proxySnippet)}
                        className="inline-flex items-center gap-1 text-foreground hover:text-primary"
                      >
                        {copiedId === `snip-${p.id}` ? (
                          <Check className="h-3 w-3 text-positive" />
                        ) : (
                          <Copy className="h-3 w-3" />
                        )}
                        {copiedId === `snip-${p.id}` ? 'Copied' : 'Copy'}
                      </button>
                    </div>
                    <pre className="overflow-x-auto rounded border border-border bg-surface px-3 py-2 font-mono text-[11px] text-foreground">
                      {proxySnippet}
                    </pre>
                  </div>
                </div>
              );
            })}
          </div>
        )}
      </Card>

      {/* Self-Hosted Path Reverse Proxy (Most Reliable) */}
      <Card className="p-5 space-y-4">
        <div className="flex flex-wrap items-start justify-between gap-3">
          <div>
            <div className="flex items-center gap-2">
              <ShieldCheck className="h-4 w-4 text-positive" />
              <h2 className="text-xs font-semibold text-foreground">
                First-Party Path Proxy (Most Reliable)
              </h2>
              <Badge variant="positive">Recommended</Badge>
            </div>
            <p className="mt-1 text-[11px] text-muted">
              Proxy a neutral path on your own domain directly to Traction. Because requests stay
              first-party with no CNAME to Traction, uBlock Origin and DNS-level blockers cannot
              fingerprint them.
            </p>
          </div>
          <div className="flex items-center gap-2">
            <label className="text-[11px] text-muted whitespace-nowrap">Proxy path</label>
            <Input
              value={pathPrefix}
              onChange={(e) => setPathPrefix(e.target.value)}
              className="w-28 font-mono"
              placeholder="/_t"
            />
          </div>
        </div>

        {/* Matching 1-line script snippet */}
        <div className="space-y-1.5">
          <div className="flex items-center justify-between text-[11px] text-muted">
            <span>1. Add this script tag to your app (uses short endpoints /t.js, /e, /f, /r)</span>
            <button
              type="button"
              onClick={() => copyText('path-script', pathSnippet)}
              className="inline-flex items-center gap-1 text-foreground hover:text-primary"
            >
              {copiedId === 'path-script' ? (
                <Check className="h-3 w-3 text-positive" />
              ) : (
                <Copy className="h-3 w-3" />
              )}
              {copiedId === 'path-script' ? 'Copied' : 'Copy'}
            </button>
          </div>
          <pre className="overflow-x-auto rounded-md border border-border bg-background px-3 py-2.5 font-mono text-[11px] text-foreground">
            {pathSnippet}
          </pre>
        </div>

        {/* Platform rewrite templates */}
        <div className="space-y-2">
          <div className="flex flex-wrap items-center justify-between gap-2">
            <span className="text-[11px] text-muted">
              2. Forward <code className="font-mono text-foreground">{cleanPrefix}/*</code> to{' '}
              <code className="font-mono text-foreground">{origin}/*</code>
            </span>
            <div className="flex flex-wrap items-center rounded-md border border-border bg-background p-0.5">
              {(Object.keys(configSnippets) as ProxyTemplate[]).map((key) => (
                <button
                  key={key}
                  type="button"
                  onClick={() => setTemplate(key)}
                  className={`rounded px-2 py-1 text-[11px] font-medium transition-colors ${
                    template === key
                      ? 'bg-surface-elevated text-foreground border border-border'
                      : 'text-muted hover:text-foreground border border-transparent'
                  }`}
                >
                  {configSnippets[key].label}
                </button>
              ))}
            </div>
          </div>

          <div className="rounded-md border border-border bg-background">
            <div className="flex items-center justify-between border-b border-border px-3 py-1.5 text-[11px] text-subtle">
              <span className="font-mono">{activeTemplate.filename}</span>
              <button
                type="button"
                onClick={() => copyText('tpl-code', activeTemplate.code)}
                className="inline-flex items-center gap-1 text-foreground hover:text-primary"
              >
                {copiedId === 'tpl-code' ? (
                  <Check className="h-3 w-3 text-positive" />
                ) : (
                  <Copy className="h-3 w-3" />
                )}
                {copiedId === 'tpl-code' ? 'Copied' : 'Copy'}
              </button>
            </div>
            <pre className="overflow-x-auto p-3.5 font-mono text-[11px] leading-relaxed text-foreground">
              {activeTemplate.code}
            </pre>
          </div>
        </div>
      </Card>

      {/* CheckCircle2 guard */}
      <span className="hidden">
        <CheckCircle2 />
      </span>
    </div>
  );
}
