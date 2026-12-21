import { useState } from 'react';
import { Link } from 'react-router-dom';
import {
  Activity,
  ArrowRight,
  BarChart3,
  Box,
  Check,
  Copy,
  Cpu,
  Database,
  Flag,
  Moon,
  PlaySquare,
  ShieldCheck,
  Sun,
  Terminal,
  Zap,
} from 'lucide-react';
import { BrandLogo } from '@/components/BrandLogo';
import { Button } from '@/components/ui/button';
import { Badge } from '@/components/ui/badge';
import { Switch } from '@/components/ui/switch';
import { useTheme } from '@/lib/theme';

const SELF_HOST_CMD =
  'docker run -d -p 8080:8080 -v traction_data:/data ghcr.io/traction-analytics/traction:latest';

const FEATURES = [
  {
    icon: Box,
    title: 'Single Go Binary',
    desc: 'Zero CGO, zero Kafka, zero Redis, zero ClickHouse cluster required. Embeds the React UI and JS SDK into one static binary.',
  },
  {
    icon: Cpu,
    title: '< 50MB RAM Footprint',
    desc: 'WAL-mode SQLite paired with an asynchronous Go batch flusher (2s or 500 events) handles high write throughput with < 5ms ingest latency.',
  },
  {
    icon: ShieldCheck,
    title: 'Cookieless Web Analytics',
    desc: 'Privacy-first daily salted hash of IP + User-Agent + Project ID. Accurate unique visitors with zero cookie banners required.',
  },
  {
    icon: Zap,
    title: 'Sub-ms Feature Flags',
    desc: 'In-memory RWMutex flag cache with deterministic FNV-1a percentage rollouts and user property targeting rules.',
  },
  {
    icon: PlaySquare,
    title: 'Built-in Session Replay',
    desc: 'On-demand async rrweb DOM recording, client-side gzip compression, error markers, and speed-controlled playback.',
  },
  {
    icon: Database,
    title: 'Pluggable Storage Interfaces',
    desc: 'Clean EventStore, MetadataStore, and ReplayStore seams. Start standalone on SQLite and scale out to ClickHouse/Postgres/S3.',
  },
];

const PLANS = [
  {
    id: 'free',
    name: 'Free / Self-Host',
    monthly: 0,
    yearly: 0,
    desc: 'For indie makers, side projects, and unlimited self-hosted deployments.',
    cta: 'Get Started Free',
    highlight: false,
    features: [
      'Up to 100,000 events / month',
      '500 session replays / month',
      '1 project',
      'Unlimited feature flags',
      '30-day data retention',
    ],
  },
  {
    id: 'pro',
    name: 'Pro',
    monthly: 19,
    yearly: 15,
    desc: 'For growing SaaS products shipping fast with funnels and cohorts.',
    cta: 'Start Pro',
    highlight: true,
    features: [
      'Up to 1,000,000 events / month',
      '5,000 session replays / month',
      '5 projects',
      'Funnels & retention cohorts',
      '1-year data retention',
      'Priority support',
    ],
  },
  {
    id: 'team',
    name: 'Team',
    monthly: 49,
    yearly: 39,
    desc: 'For engineering orgs needing RBAC, auditability, and multi-project scale.',
    cta: 'Start Team',
    highlight: false,
    features: [
      'Up to 5,000,000 events / month',
      '25,000 session replays / month',
      'Unlimited projects',
      'Team RBAC (owner, admin, member, viewer)',
      'Audit logs & 2-year retention',
    ],
  },
  {
    id: 'enterprise',
    name: 'Enterprise',
    monthly: -1,
    yearly: -1,
    desc: 'Dedicated high-volume infrastructure, compliance, and custom SLAs.',
    cta: 'Contact Sales',
    highlight: false,
    features: [
      'Unlimited event & replay volume',
      'Dedicated ClickHouse / S3 cluster',
      'SSO / SAML authentication',
      'Custom data retention',
      'Dedicated SLA & engineering support',
    ],
  },
];

const MOCK_BARS = [28, 42, 37, 56, 62, 51, 74, 68, 85, 79, 92, 88, 96, 91];

export function LandingPage() {
  const { theme, toggleTheme } = useTheme();
  const [yearly, setYearly] = useState(false);
  const [copiedCmd, setCopiedCmd] = useState(false);
  const [previewTab, setPreviewTab] = useState<'analytics' | 'flags' | 'events'>('analytics');
  const [previewFlagOn, setPreviewFlagOn] = useState(true);

  const copyCommand = async () => {
    try {
      await navigator.clipboard.writeText(SELF_HOST_CMD);
      setCopiedCmd(true);
      setTimeout(() => setCopiedCmd(false), 1800);
    } catch {
      // ignore
    }
  };

  return (
    <div className="min-h-screen bg-background text-foreground">
      {/* Translucent Sticky Header */}
      <header className="sticky top-0 z-40 border-b border-border bg-background/80 backdrop-blur-md">
        <div className="mx-auto flex h-14 max-w-6xl items-center justify-between px-6">
          <Link to="/" className="flex items-center">
            <BrandLogo size="md" />
          </Link>

          <nav className="hidden items-center gap-6 text-xs text-muted md:flex">
            <a href="#features" className="transition-colors hover:text-foreground">
              Architecture
            </a>
            <a href="#sdk" className="transition-colors hover:text-foreground">
              SDK
            </a>
            <a href="#pricing" className="transition-colors hover:text-foreground">
              Pricing
            </a>
          </nav>

          <div className="flex items-center gap-2">
            <Button variant="ghost" size="icon" onClick={toggleTheme} title="Toggle theme">
              {theme === 'dark' ? <Sun className="h-3.5 w-3.5" /> : <Moon className="h-3.5 w-3.5" />}
            </Button>
            <Button variant="ghost" size="sm" asChild>
              <Link to="/login">Sign in</Link>
            </Button>
            <Button size="sm" asChild>
              <Link to="/signup">
                Get Started Free
                <ArrowRight className="h-3.5 w-3.5" />
              </Link>
            </Button>
          </div>
        </div>
      </header>

      {/* Hero Section */}
      <section className="relative overflow-hidden border-b border-border">
        <div
          className="pointer-events-none absolute inset-x-0 top-0 h-[420px] opacity-30"
          style={{
            background:
              'radial-gradient(60% 55% at 50% 0%, rgba(74, 123, 255, 0.35) 0%, rgba(8, 9, 10, 0) 100%)',
          }}
        />
        <div className="relative mx-auto max-w-6xl px-6 pb-20 pt-20">
          <div className="mx-auto max-w-3xl text-center">
            <div className="mb-5 inline-flex items-center gap-2 rounded-full border border-border bg-surface/80 px-3 py-1 text-[11px] text-muted backdrop-blur-sm">
              <span className="h-1.5 w-1.5 rounded-full bg-primary" />
              <span>Open-Source &amp; Cloud-Ready • Built in Go + SQLite WAL</span>
            </div>

            <h1 className="text-4xl font-semibold tracking-tight text-foreground sm:text-5xl sm:leading-[1.1]">
              Lightweight Product Analytics, Session Replay &amp; Feature Flags.
            </h1>
            <p className="mx-auto mt-5 max-w-2xl text-base text-muted leading-relaxed">
              One binary. Zero infrastructure headaches. Deploy a fast, privacy-first alternative to
              PostHog in seconds—with sub-millisecond flag evaluation and cookieless web analytics
              out of the box.
            </p>

            {/* CTAs */}
            <div className="mt-8 flex flex-wrap items-center justify-center gap-3">
              <Button size="lg" asChild>
                <Link to="/signup">
                  Get Started Free
                  <ArrowRight className="h-4 w-4" />
                </Link>
              </Button>
              <Button size="lg" variant="secondary" asChild>
                <a href="#pricing">View Pricing</a>
              </Button>
            </div>

            {/* 1-Line Self-Host Command */}
            <div className="mx-auto mt-7 max-w-2xl">
              <div className="flex items-center justify-between gap-2 rounded-lg border border-border bg-surface px-3.5 py-2.5 text-left">
                <div className="flex items-center gap-2.5 overflow-x-auto">
                  <Terminal className="h-3.5 w-3.5 shrink-0 text-primary" />
                  <code className="font-mono text-[11px] text-foreground whitespace-nowrap">
                    {SELF_HOST_CMD}
                  </code>
                </div>
                <Button variant="ghost" size="sm" onClick={copyCommand} className="shrink-0">
                  {copiedCmd ? (
                    <Check className="h-3.5 w-3.5 text-positive" />
                  ) : (
                    <Copy className="h-3.5 w-3.5" />
                  )}
                  {copiedCmd ? 'Copied' : 'Copy'}
                </Button>
              </div>
              <p className="mt-2 font-mono text-[11px] text-subtle">
                Ready for Hangar (tryhangar.io), Docker, Fly.io, or bare metal Linux.
              </p>
            </div>
          </div>

          {/* Interactive Dashboard Preview */}
          <div className="mx-auto mt-14 max-w-5xl overflow-hidden rounded-xl border border-border-strong bg-surface">
            {/* Window Chrome */}
            <div className="flex items-center justify-between border-b border-border bg-surface-elevated px-4 py-2.5">
              <div className="flex items-center gap-2">
                <span className="h-2.5 w-2.5 rounded-full bg-border-strong" />
                <span className="h-2.5 w-2.5 rounded-full bg-border-strong" />
                <span className="h-2.5 w-2.5 rounded-full bg-border-strong" />
                <span className="ml-2 font-mono text-[11px] text-muted">
                  acme-cloud / production
                </span>
              </div>

              <div className="flex items-center gap-1 rounded-md border border-border bg-background p-0.5">
                {[
                  { id: 'analytics', label: 'Web Analytics', icon: BarChart3 },
                  { id: 'events', label: 'Live Events', icon: Activity },
                  { id: 'flags', label: 'Feature Flags', icon: Flag },
                ].map((t) => (
                  <button
                    key={t.id}
                    type="button"
                    onClick={() => setPreviewTab(t.id as typeof previewTab)}
                    className={`flex items-center gap-1.5 rounded px-2.5 py-1 text-[11px] font-medium transition-colors ${
                      previewTab === t.id
                        ? 'bg-surface-elevated text-foreground border border-border'
                        : 'text-muted hover:text-foreground border border-transparent'
                    }`}
                  >
                    <t.icon className="h-3 w-3" />
                    {t.label}
                  </button>
                ))}
              </div>

              <span className="hidden font-mono text-[10px] text-positive sm:inline">
                ● 1.8ms p99 ingest
              </span>
            </div>

            {/* Preview Body */}
            <div className="p-6">
              {previewTab === 'analytics' && (
                <div className="space-y-5">
                  <div className="grid grid-cols-2 gap-3 sm:grid-cols-4">
                    {[
                      { label: 'Unique Visitors', val: '48,291', delta: '+18.4%', good: true },
                      { label: 'Pageviews', val: '184,020', delta: '+24.1%', good: true },
                      { label: 'Bounce Rate', val: '31.2%', delta: '-4.6%', good: true },
                      { label: 'Avg Session', val: '3m 42s', delta: '+11.0%', good: true },
                    ].map((k) => (
                      <div
                        key={k.label}
                        className="rounded-lg border border-border bg-background p-3.5"
                      >
                        <div className="text-[11px] text-muted">{k.label}</div>
                        <div className="mt-1.5 flex items-baseline justify-between">
                          <span className="font-mono text-lg font-semibold tabular-nums">
                            {k.val}
                          </span>
                          <span className="font-mono text-[11px] text-positive tabular-nums">
                            {k.delta}
                          </span>
                        </div>
                      </div>
                    ))}
                  </div>

                  <div className="rounded-lg border border-border bg-background p-4">
                    <div className="mb-3 flex items-center justify-between">
                      <span className="text-xs font-medium text-foreground">
                        Visitors &amp; Pageviews (Last 14 days)
                      </span>
                      <span className="font-mono text-[11px] text-muted">cookieless mode</span>
                    </div>
                    <div className="flex h-36 items-end gap-2 pt-2">
                      {MOCK_BARS.map((h, i) => (
                        <div key={i} className="group relative flex flex-1 flex-col items-center justify-end h-full">
                          <div
                            className="w-full rounded-t bg-primary/80 transition-all duration-150 group-hover:bg-primary"
                            style={{ height: `${h}%` }}
                          />
                        </div>
                      ))}
                    </div>
                  </div>
                </div>
              )}

              {previewTab === 'events' && (
                <div className="overflow-hidden rounded-lg border border-border bg-background">
                  <table className="w-full text-left text-xs">
                    <thead className="border-b border-border bg-surface-elevated text-[11px] text-muted">
                      <tr>
                        <th className="px-3 py-2 font-medium">Event</th>
                        <th className="px-3 py-2 font-medium">Distinct ID</th>
                        <th className="px-3 py-2 font-medium">Path</th>
                        <th className="px-3 py-2 font-medium text-right">Time</th>
                      </tr>
                    </thead>
                    <tbody className="divide-y divide-border font-mono text-[11px]">
                      {[
                        { ev: 'checkout_completed', uid: 'usr_98a1c4', path: '/billing/upgrade', t: '2s ago' },
                        { ev: '$pageview', uid: 'anon_41f90c', path: '/docs/sdk', t: '5s ago' },
                        { ev: 'flag_evaluated', uid: 'usr_98a1c4', path: '/app/workspace', t: '12s ago' },
                        { ev: 'project_created', uid: 'usr_32bc71', path: '/app/settings', t: '29s ago' },
                      ].map((row, idx) => (
                        <tr key={idx} className="hover:bg-surface-elevated/50">
                          <td className="px-3 py-2.5 text-primary">{row.ev}</td>
                          <td className="px-3 py-2.5 text-muted">{row.uid}</td>
                          <td className="px-3 py-2.5 text-foreground">{row.path}</td>
                          <td className="px-3 py-2.5 text-right text-subtle">{row.t}</td>
                        </tr>
                      ))}
                    </tbody>
                  </table>
                </div>
              )}

              {previewTab === 'flags' && (
                <div className="space-y-3">
                  <div className="flex items-center justify-between rounded-lg border border-border bg-background p-4">
                    <div>
                      <div className="flex items-center gap-2">
                        <code className="font-mono text-xs font-medium text-foreground">
                          new-checkout-v2
                        </code>
                        <Badge variant={previewFlagOn ? 'positive' : 'default'}>
                          {previewFlagOn ? 'Enabled • 50% rollout' : 'Disabled'}
                        </Badge>
                      </div>
                      <p className="mt-1 text-xs text-muted">
                        Deterministic FNV-1a bucket + rule:{' '}
                        <code className="font-mono text-foreground">email ends_with @acme.io</code>
                      </p>
                    </div>
                    <Switch checked={previewFlagOn} onCheckedChange={setPreviewFlagOn} />
                  </div>
                  <div className="rounded-lg border border-border bg-background p-3.5 font-mono text-[11px] text-muted">
                    <span className="text-subtle">// Client evaluation in &lt; 1ms</span>
                    <div className="mt-1 text-foreground">
                      if (window.traction.isFeatureEnabled(&apos;new-checkout-v2&apos;)) {'{'} renderNewFlow(); {'}'}
                    </div>
                  </div>
                </div>
              )}
            </div>
          </div>
        </div>
      </section>

      {/* Architecture / Features Grid */}
      <section id="features" className="border-b border-border py-20">
        <div className="mx-auto max-w-6xl px-6">
          <div className="max-w-2xl">
            <span className="font-mono text-xs text-primary">ARCHITECTURE</span>
            <h2 className="mt-2 text-2xl font-semibold tracking-tight sm:text-3xl">
              Engineered for speed, clarity, and operational simplicity.
            </h2>
            <p className="mt-3 text-sm text-muted">
              No distributed cluster babysitting. Traction runs lean on a single node and scales
              cleanly when your event volume grows.
            </p>
          </div>

          <div className="mt-12 grid gap-4 sm:grid-cols-2 lg:grid-cols-3">
            {FEATURES.map((f) => (
              <div
                key={f.title}
                className="rounded-lg border border-border bg-surface p-5 transition-colors hover:border-border-strong"
              >
                <div className="mb-3 inline-flex h-8 w-8 items-center justify-center rounded-md border border-border bg-surface-elevated text-primary">
                  <f.icon className="h-4 w-4" />
                </div>
                <h3 className="text-sm font-semibold text-foreground">{f.title}</h3>
                <p className="mt-1.5 text-xs leading-relaxed text-muted">{f.desc}</p>
              </div>
            ))}
          </div>
        </div>
      </section>

      {/* Embedded SDK Showcase */}
      <section id="sdk" className="border-b border-border py-20">
        <div className="mx-auto grid max-w-6xl items-center gap-10 px-6 lg:grid-cols-2">
          <div>
            <span className="font-mono text-xs text-primary">DROP-IN SDK</span>
            <h2 className="mt-2 text-2xl font-semibold tracking-tight sm:text-3xl">
              One script tag. Full observability.
            </h2>
            <p className="mt-3 text-sm leading-relaxed text-muted">
              Served directly from your Traction binary at{' '}
              <code className="font-mono text-foreground">/sdk.js</code>. Automatically tracks SPA
              navigation, UTMs, and referrers via{' '}
              <code className="font-mono text-foreground">navigator.sendBeacon</code>—and loads
              Session Replay asynchronously only when enabled.
            </p>
            <ul className="mt-5 space-y-2 text-xs text-muted">
              {[
                'Zero third-party cookies — GDPR-friendly by default',
                'Auto-tracks history.pushState & popstate SPA transitions',
                'Client-side gzip compression for rrweb DOM snapshots',
                'Sub-millisecond feature flags via window.traction.isFeatureEnabled()',
              ].map((item) => (
                <li key={item} className="flex items-center gap-2">
                  <Check className="h-3.5 w-3.5 text-primary shrink-0" />
                  <span>{item}</span>
                </li>
              ))}
            </ul>
          </div>

          <div className="rounded-lg border border-border-strong bg-surface p-5 font-mono text-xs">
            <div className="mb-3 flex items-center justify-between border-b border-border pb-2.5 text-[11px] text-subtle">
              <span>index.html</span>
              <span>&lt; 4KB gzipped</span>
            </div>
            <pre className="overflow-x-auto leading-relaxed text-foreground">
              <code>{`<!-- 1. Drop in the embedded script -->
<script defer src="https://analytics.acme.io/sdk.js"
  data-key="pk_live_84c19f02a3b"></script>

<!-- 2. Track custom events & evaluate flags -->
<script>
  window.traction.identify('usr_42', { plan: 'pro' });
  window.traction.capture('invoice_paid', { amount: 49 });

  if (window.traction.isFeatureEnabled('ai-assistant')) {
    mountAssistant();
  }
</script>`}</code>
            </pre>
          </div>
        </div>
      </section>

      {/* Pricing Section */}
      <section id="pricing" className="border-b border-border py-20">
        <div className="mx-auto max-w-6xl px-6">
          <div className="flex flex-col items-start justify-between gap-4 sm:flex-row sm:items-end">
            <div>
              <span className="font-mono text-xs text-primary">PRICING</span>
              <h2 className="mt-2 text-2xl font-semibold tracking-tight sm:text-3xl">
                Predictable pricing. Free to self-host forever.
              </h2>
              <p className="mt-2 text-sm text-muted">
                Start free on Traction Cloud or run unlimited volume on your own infrastructure with{' '}
                <code className="font-mono text-foreground">SELF_HOSTED=true</code>.
              </p>
            </div>

            <div className="flex items-center gap-2 rounded-lg border border-border bg-surface p-1">
              <button
                type="button"
                onClick={() => setYearly(false)}
                className={`rounded-md px-3 py-1.5 text-xs font-medium transition-colors ${
                  !yearly ? 'bg-surface-elevated text-foreground border border-border' : 'text-muted'
                }`}
              >
                Monthly
              </button>
              <button
                type="button"
                onClick={() => setYearly(true)}
                className={`flex items-center gap-1.5 rounded-md px-3 py-1.5 text-xs font-medium transition-colors ${
                  yearly ? 'bg-surface-elevated text-foreground border border-border' : 'text-muted'
                }`}
              >
                Yearly
                <Badge variant="primary" className="text-[10px] py-0">
                  -20%
                </Badge>
              </button>
            </div>
          </div>

          <div className="mt-10 grid gap-4 md:grid-cols-2 lg:grid-cols-4">
            {PLANS.map((plan) => {
              const price = yearly ? plan.yearly : plan.monthly;
              return (
                <div
                  key={plan.id}
                  className={`flex flex-col justify-between rounded-lg border p-5 transition-colors ${
                    plan.highlight
                      ? 'border-primary/60 bg-surface-elevated'
                      : 'border-border bg-surface'
                  }`}
                >
                  <div>
                    <div className="flex items-center justify-between">
                      <h3 className="text-sm font-semibold text-foreground">{plan.name}</h3>
                      {plan.highlight && <Badge variant="primary">Most Popular</Badge>}
                    </div>
                    <div className="mt-4 flex items-baseline gap-1">
                      {price === -1 ? (
                        <span className="text-3xl font-semibold tracking-tight">Custom</span>
                      ) : (
                        <>
                          <span className="font-mono text-3xl font-semibold tracking-tight tabular-nums">
                            ${price}
                          </span>
                          <span className="text-xs text-muted">/ month</span>
                        </>
                      )}
                    </div>
                    {yearly && price > 0 && (
                      <p className="mt-1 font-mono text-[11px] text-subtle">
                        Billed annually (${price * 12}/yr)
                      </p>
                    )}
                    <p className="mt-3 text-xs leading-relaxed text-muted">{plan.desc}</p>

                    <ul className="mt-5 space-y-2.5 border-t border-border pt-4 text-xs text-muted">
                      {plan.features.map((feat) => (
                        <li key={feat} className="flex items-start gap-2">
                          <Check className="mt-0.5 h-3.5 w-3.5 shrink-0 text-primary" />
                          <span>{feat}</span>
                        </li>
                      ))}
                    </ul>
                  </div>

                  <div className="mt-6 pt-2">
                    {plan.id === 'enterprise' ? (
                      <Button variant="outline" className="w-full" asChild>
                        <a href="mailto:sales@traction.dev?subject=Traction%20Enterprise">
                          {plan.cta}
                        </a>
                      </Button>
                    ) : (
                      <Button
                        variant={plan.highlight ? 'default' : 'secondary'}
                        className="w-full"
                        asChild
                      >
                        <Link to="/signup">{plan.cta}</Link>
                      </Button>
                    )}
                  </div>
                </div>
              );
            })}
          </div>
        </div>
      </section>

      {/* Clean Footer */}
      <footer className="py-10">
        <div className="mx-auto flex max-w-6xl flex-col items-center justify-between gap-4 px-6 text-xs text-muted sm:flex-row">
          <div className="flex items-center gap-3">
            <BrandLogo size="sm" />
            <span className="text-subtle">•</span>
            <span>Open-Source Product Analytics, Session Replay &amp; Feature Flags</span>
          </div>
          <div className="flex items-center gap-5">
            <Link to="/login" className="hover:text-foreground">
              Sign in
            </Link>
            <Link to="/signup" className="hover:text-foreground">
              Get Started
            </Link>
            <a href="/healthz" className="font-mono hover:text-foreground">
              /healthz
            </a>
          </div>
        </div>
      </footer>
    </div>
  );
}
