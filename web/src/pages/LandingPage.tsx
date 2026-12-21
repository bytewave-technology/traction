import { useMemo, useState } from 'react';
import { Link } from 'react-router-dom';
import {
  Area,
  AreaChart,
  CartesianGrid,
  ResponsiveContainer,
  Tooltip,
  XAxis,
  YAxis,
} from 'recharts';
import {
  Activity,
  ArrowRight,
  BarChart3,
  Bug,
  Check,
  Database,
  Flag,
  FlaskConical,
  Minus,
  Moon,
  Rocket,
  ShieldCheck,
  Sun,
  Terminal,
  Zap,
} from 'lucide-react';
import { BrandLogo } from '@/components/BrandLogo';
import { ShaderBackdrop } from '@/components/ShaderBackdrop';
import { SquircleFrame } from '@/components/ui/squircle-frame';
import { CopyButton } from '@/components/ui/copy-button';
import { Button } from '@/components/ui/button';
import { Badge } from '@/components/ui/badge';
import { Switch } from '@/components/ui/switch';
import { Slider } from '@/components/ui/slider';
import { useTheme } from '@/lib/theme';

const SELF_HOST_CMD =
  'docker run -d -p 8080:8080 -v traction_data:/data ghcr.io/traction-analytics/traction:latest';

const PREVIEW_SERIES = [
  { day: 'May 1', visitors: 2140, pageviews: 6820 },
  { day: 'May 2', visitors: 2680, pageviews: 8140 },
  { day: 'May 3', visitors: 2490, pageviews: 7490 },
  { day: 'May 4', visitors: 3180, pageviews: 10200 },
  { day: 'May 5', visitors: 3640, pageviews: 11850 },
  { day: 'May 6', visitors: 3320, pageviews: 10430 },
  { day: 'May 7', visitors: 4210, pageviews: 13900 },
  { day: 'May 8', visitors: 4590, pageviews: 15240 },
  { day: 'May 9', visitors: 4120, pageviews: 13680 },
  { day: 'May 10', visitors: 4980, pageviews: 16420 },
  { day: 'May 11', visitors: 5420, pageviews: 18150 },
  { day: 'May 12', visitors: 5190, pageviews: 17320 },
  { day: 'May 13', visitors: 6040, pageviews: 20480 },
  { day: 'May 14', visitors: 6410, pageviews: 21840 },
];

// Real FNV-1a 64-bit bucket calculation matching Go & TypeScript SDKs.
function fnv1aBps(input: string): number {
  let h = 14695981039346656037n;
  const prime = 1099511628211n;
  const mask = 0xffffffffffffffffn;
  const bytes = new TextEncoder().encode(input);
  for (let i = 0; i < bytes.length; i++) {
    h ^= BigInt(bytes[i]);
    h = (h * prime) & mask;
  }
  return Number(h % 10000n);
}

const SDK_SNIPPETS: Record<'script' | 'react' | 'node' | 'go', { file: string; note: string; code: string }> = {
  script: {
    file: 'index.html',
    note: '< 4 KB gzipped · cookieless by default',
    code: `<script defer src="https://traction.acme.io/sdk.js"
  data-key="pk_live_84c19f02a3b"></script>

<script>
  window.traction.identify('usr_42', { plan: 'pro' });
  window.traction.group('org', 'acme', { seats: 12 });
  window.traction.capture('deploy_succeeded', { region: 'sa-east-1' });
</script>`,
  },
  react: {
    file: 'app/layout.tsx',
    note: 'SSR bootstrap · zero layout flicker',
    code: `import { TractionProvider, bootstrapFromServer } from '@traction/react';

export default async function RootLayout({ children }) {
  const bootstrap = await bootstrapFromServer({
    apiKey: process.env.NEXT_PUBLIC_TRACTION_KEY!,
    host: 'https://traction.acme.io',
    distinctId: user.id,
  });

  return (
    <TractionProvider apiKey={key} host={host} {...bootstrap}>
      {children}
    </TractionProvider>
  );
}`,
  },
  node: {
    file: 'server.ts',
    note: 'Local eval (~2µs) · SSE + disk snapshot',
    code: `import { Traction } from 'traction';

const traction = new Traction({
  apiKey: process.env.TRACTION_SECRET_KEY!,
  host: 'https://traction.acme.io',
  enableLocalEvaluation: true,
  snapshotPath: './.cache/traction-flags.json',
});

const res = traction.getFeatureFlagLocal('paas-pricing', 'org_acme', {
  plan: 'pro',
});`,
  },
  go: {
    file: 'main.go',
    note: 'Zero deps · atomic offline cache',
    code: `client := traction.New(traction.Config{
    APIKey: os.Getenv("TRACTION_SECRET_KEY"),
    Host:   "https://traction.acme.io",
    EnableLocalEvaluation: true,
    SnapshotPath: "./data/traction-flags.json",
})
defer client.Shutdown()

if client.IsFeatureEnabled("new-runtime", orgID, props, false) {
    deployNewRuntime()
}`,
  },
};

const COMPARE = [
  { feature: 'Single binary (< 20 MB, no Kafka/ClickHouse)', traction: true, posthog: false, growthbook: false, unleash: false, ld: false },
  { feature: 'Feature Flags + Kill Switch + SSE (< 100ms)', traction: true, posthog: true, growthbook: true, unleash: true, ld: true },
  { feature: 'Bayesian + Frequentist A/B + SRM (built-in)', traction: true, posthog: true, growthbook: true, unleash: false, ld: false },
  { feature: 'No external analytics warehouse required', traction: true, posthog: true, growthbook: false, unleash: true, ld: true },
  { feature: 'Session Replay (self-hosted rrweb) & Errors', traction: true, posthog: true, growthbook: false, unleash: false, ld: false },
  { feature: 'SQL Explorer + Funnels + Retention + Surveys', traction: true, posthog: true, growthbook: false, unleash: false, ld: false },
  { feature: 'Free to self-host without limits', traction: true, posthog: true, growthbook: true, unleash: true, ld: false },
];

const PLANS = [
  {
    id: 'self',
    name: 'Self-Hosted',
    monthly: 0,
    yearly: 0,
    desc: 'Unlimited events, replays, flags, and experiments on your own Dokploy, Hangar, or VPS.',
    cta: 'Start free',
    highlight: false,
    features: ['Single 14.7 MB Go binary', 'SQLite WAL + online backup', 'Unlimited flags & A/B tests', 'Self-hosted rrweb replay', 'Zero vendor lock-in'],
  },
  {
    id: 'pro',
    name: 'Pro Cloud',
    monthly: 19,
    yearly: 15,
    desc: 'Managed hosting with automated backups, custom proxy domains, and 1-year retention.',
    cta: 'Start Pro',
    highlight: true,
    features: ['1M events / month', '5,000 session replays', 'Unlimited Feature Flags & SSE', 'Bayesian + Frequentist A/B', 'Error tracking & Surveys'],
  },
  {
    id: 'team',
    name: 'Team',
    monthly: 49,
    yearly: 39,
    desc: 'Role-based access control, full revision audit trail, and multiple production environments.',
    cta: 'Start Team',
    highlight: false,
    features: ['5M events / month', '25,000 session replays', 'Unlimited projects & envs', 'RBAC + audit rollback', 'Priority engineering support'],
  },
];

export function LandingPage() {
  const { theme, toggleTheme } = useTheme();
  const [yearly, setYearly] = useState(true);
  const [previewTab, setPreviewTab] = useState<'analytics' | 'flags' | 'experiments' | 'errors'>('analytics');
  const [sdkTab, setSdkTab] = useState<'script' | 'react' | 'node' | 'go'>('script');

  // Interactive flag playground right inside the hero showcase!
  const [flagOn, setFlagOn] = useState(true);
  const [rolloutPct, setRolloutPct] = useState(40);
  const [demoUser, setDemoUser] = useState('org_acme_42');
  const [shipped, setShipped] = useState(false);

  const liveBucket = useMemo(() => fnv1aBps(`salt:new-paas-runtime:${demoUser || 'anon'}`), [demoUser]);
  const liveMatch = flagOn && liveBucket < rolloutPct * 100;

  return (
    <div className="min-h-screen bg-background text-foreground overflow-x-clip">
      {/* Floating Progressive-Blur Glass Header */}
      <header className="sticky top-0 z-40">
        <div className="header-blur-stack" aria-hidden="true">
          <div className="header-blur-layer-1" />
          <div className="header-blur-layer-2" />
          <div className="header-blur-layer-3" />
        </div>
        <div className="relative mx-auto flex h-16 max-w-6xl items-center justify-between px-5 sm:px-8">
          <Link to="/" className="flex items-center">
            <BrandLogo size="md" />
          </Link>

          <nav className="hidden items-center gap-1 rounded-full border border-border bg-surface/70 px-1.5 py-1 text-xs text-muted shadow-card backdrop-blur-md md:flex">
            {[
              ['#showcase', 'Product'],
              ['#compare', 'Compare'],
              ['#sdk', 'SDKs'],
              ['#pricing', 'Pricing'],
            ].map(([href, lbl]) => (
              <a
                key={href}
                href={href}
                className="rounded-full px-3 py-1 transition-colors hover:bg-secondary/70 hover:text-foreground"
              >
                {lbl}
              </a>
            ))}
          </nav>

          <div className="flex items-center gap-1.5">
            <Button variant="ghost" size="icon" onClick={toggleTheme} title="Toggle theme">
              {theme === 'dark' ? <Sun className="h-3.5 w-3.5" /> : <Moon className="h-3.5 w-3.5" />}
            </Button>
            <Button variant="ghost" size="sm" asChild>
              <Link to="/login">Sign in</Link>
            </Button>
            <Button size="sm" className="rounded-full px-3.5" asChild>
              <Link to="/signup">
                Get started
                <ArrowRight className="h-3.5 w-3.5" />
              </Link>
            </Button>
          </div>
        </div>
      </header>

      {/* HERO WITH HAND-CRAFTED WEBGL 8x8 BAYER DITHERED COBALT RIBBON */}
      <section className="relative pb-24 pt-14 sm:pt-20">
        <ShaderBackdrop
          alpha={theme === 'dark' ? 0.56 : 0.42}
          className="pointer-events-none absolute inset-x-0 -top-16 h-[680px] w-full"
        />
        <div
          aria-hidden="true"
          className="pointer-events-none absolute inset-x-0 top-[460px] h-64 bg-gradient-to-b from-transparent to-background"
        />

        <div className="relative mx-auto max-w-6xl px-5 sm:px-8">
          <div className="mx-auto max-w-3xl text-center">
            <div className="mb-6 inline-flex items-center gap-2 rounded-full border border-border bg-surface/80 px-3 py-1 text-[11.5px] text-muted shadow-card backdrop-blur-md">
              <span className="h-1.5 w-1.5 rounded-full bg-primary animate-pulse" />
              <span>14.7 MB Go binary · SQLite WAL · Zero Kafka or ClickHouse</span>
            </div>

            <h1 className="text-[40px] font-normal leading-[1.04] tracking-[-0.036em] text-foreground sm:text-[62px]">
              Product analytics, feature flags &amp; A/B tests without the cluster.
            </h1>

            <p className="mx-auto mt-5 max-w-xl text-[15px] leading-relaxed text-muted sm:text-[16.5px]">
              The calm, self-hostable replacement for PostHog, LaunchDarkly, Unleash, and GrowthBook—compiled into one fast binary with real-time SSE flags and native Bayesian experiments.
            </p>

            {/* Primary CTA Row */}
            <div className="mt-8 flex flex-wrap items-center justify-center gap-2.5">
              <Button size="lg" className="rounded-full px-6" asChild>
                <Link to="/signup">
                  Create free workspace
                  <ArrowRight className="h-4 w-4" />
                </Link>
              </Button>
              <Button size="lg" variant="secondary" className="rounded-full px-5" asChild>
                <a href="#showcase">Try live preview</a>
              </Button>
            </div>

            {/* Tactile 1-Line Self-Host Pill */}
            <div className="mx-auto mt-7 max-w-2xl">
              <div className="flex items-center justify-between gap-2 rounded-2xl border border-border bg-surface/85 py-2 pl-4 pr-2 shadow-card backdrop-blur-md">
                <div className="flex items-center gap-2.5 overflow-x-auto">
                  <Terminal className="h-3.5 w-3.5 shrink-0 text-primary" />
                  <code className="whitespace-nowrap font-mono text-[11px] text-foreground/90">
                    {SELF_HOST_CMD}
                  </code>
                </div>
                <CopyButton text={SELF_HOST_CMD} label="Copy command" showText className="shrink-0 bg-secondary/70" />
              </div>
              <p className="mt-2.5 font-mono text-[10.5px] text-subtle">
                Deploy in seconds on Dokploy, Hangar, Fly.io, or any Linux VPS.
              </p>
            </div>
          </div>

          {/* GRAND NESTED-SQUIRCLE INTERACTIVE SHOWCASE */}
          <div id="showcase" className="mx-auto mt-14 max-w-5xl scroll-mt-24">
            <SquircleFrame
              header={
                <div className="flex flex-wrap items-center justify-between gap-3">
                  <div className="flex items-center gap-2.5">
                    <div className="flex items-center gap-1.5">
                      <span className="h-2.5 w-2.5 rounded-full bg-border-strong" />
                      <span className="h-2.5 w-2.5 rounded-full bg-border-strong" />
                      <span className="h-2.5 w-2.5 rounded-full bg-border-strong" />
                    </div>
                    <span className="h-3 w-px bg-border" />
                    <span className="font-mono text-[11px] text-muted">acme-paas / production</span>
                  </div>

                  <div className="seg-group">
                    {[
                      { id: 'analytics', label: 'Analytics', icon: BarChart3 },
                      { id: 'flags', label: 'Flags Pro', icon: Flag },
                      { id: 'experiments', label: 'A/B Test', icon: FlaskConical },
                      { id: 'errors', label: 'Errors & SQL', icon: Bug },
                    ].map((t) => (
                      <button
                        key={t.id}
                        type="button"
                        onClick={() => setPreviewTab(t.id as typeof previewTab)}
                        className={`seg-pill ${previewTab === t.id ? 'seg-pill-active' : 'seg-pill-idle'}`}
                      >
                        <t.icon className="h-3 w-3" />
                        {t.label}
                      </button>
                    ))}
                  </div>

                  <span className="hidden items-center gap-1.5 font-mono text-[10.5px] text-positive sm:inline-flex">
                    <span className="h-1.5 w-1.5 rounded-full bg-positive" />
                    SSE live · 1.8ms
                  </span>
                </div>
              }
              innerClassName="p-5 sm:p-6"
            >
              {/* TAB 1: ANALYTICS */}
              {previewTab === 'analytics' && (
                <div key="analytics" className="pane-in space-y-4">
                  <div className="grid grid-cols-2 gap-3 sm:grid-cols-4">
                    {[
                      { label: 'Visitors', val: '48,291', delta: '+18.4%' },
                      { label: 'Pageviews', val: '184,020', delta: '+24.1%' },
                      { label: 'Bounce rate', val: '31.2%', delta: '-4.6%' },
                      { label: 'Avg. visit', val: '3m 42s', delta: '+11.0%' },
                    ].map((k) => (
                      <div key={k.label} className="rounded-xl border border-border bg-background/60 p-3.5">
                        <div className="text-[11px] text-muted">{k.label}</div>
                        <div className="mt-1.5 flex items-baseline justify-between gap-2">
                          <span className="text-[22px] font-normal tracking-tight tabular-nums text-foreground">
                            {k.val}
                          </span>
                          <span className="font-mono text-[10.5px] text-positive tabular-nums">{k.delta}</span>
                        </div>
                      </div>
                    ))}
                  </div>

                  <div className="rounded-xl border border-border bg-background/50 p-4">
                    <div className="mb-2 flex items-center justify-between text-xs">
                      <span className="font-medium text-foreground">Traffic over time</span>
                      <span className="font-mono text-[10.5px] text-subtle">cookieless · last 14 days</span>
                    </div>
                    <div className="h-52 w-full">
                      <ResponsiveContainer width="100%" height="100%">
                        <AreaChart data={PREVIEW_SERIES} margin={{ top: 8, right: 6, left: -20, bottom: 0 }}>
                          <defs>
                            <linearGradient id="landingArea" x1="0" y1="0" x2="0" y2="1">
                              <stop offset="0%" stopColor="var(--primary)" stopOpacity={0.28} />
                              <stop offset="100%" stopColor="var(--primary)" stopOpacity={0} />
                            </linearGradient>
                          </defs>
                          <CartesianGrid strokeDasharray="2 4" stroke="var(--border)" vertical={false} />
                          <XAxis dataKey="day" tick={{ fontSize: 10.5, fill: 'rgb(var(--fg-subtle-rgb))' }} axisLine={false} tickLine={false} minTickGap={22} />
                          <YAxis tick={{ fontSize: 10.5, fill: 'rgb(var(--fg-subtle-rgb))' }} axisLine={false} tickLine={false} />
                          <Tooltip
                            contentStyle={{
                              backgroundColor: 'rgba(25,25,25,0.9)',
                              border: '1px solid rgba(255,255,255,0.12)',
                              borderRadius: '10px',
                              fontSize: '11.5px',
                              color: '#ededed',
                            }}
                          />
                          <Area type="monotone" dataKey="visitors" stroke="var(--primary)" strokeWidth={1.8} fill="url(#landingArea)" />
                        </AreaChart>
                      </ResponsiveContainer>
                    </div>
                  </div>
                </div>
              )}

              {/* TAB 2: LIVE INTERACTIVE FEATURE FLAGS PLAYGROUND */}
              {previewTab === 'flags' && (
                <div key="flags" className="pane-in grid gap-4 md:grid-cols-2">
                  <div className="space-y-4 rounded-xl border border-border bg-background/60 p-4">
                    <div className="flex items-start justify-between gap-3">
                      <div>
                        <div className="flex items-center gap-2">
                          <code className="font-mono text-xs font-medium text-foreground">new-paas-runtime</code>
                          <Badge variant={flagOn ? 'positive' : 'default'}>{flagOn ? 'ON' : 'OFF'}</Badge>
                        </div>
                        <p className="mt-1 text-xs text-muted">
                          Interactive kill switch &amp; 10,000-bucket FNV-1a rollout.
                        </p>
                      </div>
                      <Switch checked={flagOn} onCheckedChange={setFlagOn} />
                    </div>

                    <div className="space-y-2 rounded-lg bg-secondary/50 p-3">
                      <div className="flex items-center justify-between text-xs">
                        <span className="text-muted">Rollout percentage</span>
                        <span className="font-mono font-medium text-primary tabular-nums">{rolloutPct}%</span>
                      </div>
                      <Slider value={[rolloutPct]} min={0} max={100} step={1} onValueChange={([v]) => setRolloutPct(v)} />
                    </div>

                    <div className="space-y-1.5">
                      <label className="text-[11px] text-muted">Test any tenant / distinct_id live:</label>
                      <input
                        value={demoUser}
                        onChange={(e) => setDemoUser(e.target.value)}
                        className="h-9 w-full rounded-lg border border-border bg-surface px-3 font-mono text-xs text-foreground outline-none focus:border-primary"
                        placeholder="org_acme_42"
                      />
                    </div>
                  </div>

                  <div className="flex flex-col justify-between rounded-xl border border-border bg-background/60 p-4 font-mono text-xs">
                    <div className="space-y-3">
                      <div className="flex items-center justify-between">
                        <span className="text-[11px] text-subtle">Evaluation trace</span>
                        <Badge variant={liveMatch ? 'positive' : 'default'}>
                          {liveMatch ? 'MATCH → treatment' : flagOn ? 'OUTSIDE → control' : 'DISABLED'}
                        </Badge>
                      </div>
                      <div className="space-y-1.5 text-[11px]">
                        <div className="flex justify-between rounded-lg bg-surface px-3 py-2 border border-border/60">
                          <span className="text-muted">1. enabled</span>
                          <span className={flagOn ? 'text-positive' : 'text-negative'}>{String(flagOn)}</span>
                        </div>
                        <div className="flex justify-between rounded-lg bg-surface px-3 py-2 border border-border/60">
                          <span className="text-muted">2. hash(salt + key + id)</span>
                          <span className="text-foreground tabular-nums">{liveBucket} / 10000</span>
                        </div>
                        <div className="flex justify-between rounded-lg bg-surface px-3 py-2 border border-border/60">
                          <span className="text-muted">3. threshold ({rolloutPct}%)</span>
                          <span className="text-foreground tabular-nums">{rolloutPct * 100} bps</span>
                        </div>
                      </div>
                    </div>
                    <p className="mt-3 text-[10.5px] text-subtle">
                      Exact same FNV-1a 64-bit hash used in Go server, Node SDK, and browser.
                    </p>
                  </div>
                </div>
              )}

              {/* TAB 3: BAYESIAN + FREQUENTIST A/B EXPERIMENT */}
              {previewTab === 'experiments' && (
                <div key="experiments" className="pane-in space-y-4">
                  <div className="flex flex-wrap items-center justify-between gap-2">
                    <div className="flex items-center gap-2">
                      <span className="text-sm font-medium text-foreground">Simplified Onboarding Flow</span>
                      <Badge variant={shipped ? 'primary' : 'positive'}>{shipped ? 'Shipped 100%' : 'Running'}</Badge>
                      <Badge variant="positive">SRM OK · p=0.84</Badge>
                    </div>
                    <Button
                      size="sm"
                      variant={shipped ? 'secondary' : 'default'}
                      onClick={() => setShipped((s) => !s)}
                    >
                      <Rocket className="h-3.5 w-3.5" />
                      {shipped ? 'Winner shipped!' : 'Ship winner (100%)'}
                    </Button>
                  </div>

                  <div className="grid gap-3 md:grid-cols-2">
                    {[
                      { key: 'control', users: '4,102', rate: '11.8%', lift: 'baseline', bayes: 3.1, pval: '—', win: false },
                      { key: 'treatment', users: '4,089', rate: '14.0%', lift: '+18.6%', bayes: 96.9, pval: '0.0028', win: true },
                    ].map((v) => (
                      <div key={v.key} className={`rounded-xl border p-4 ${v.win ? 'border-primary/40 bg-primary/5' : 'border-border bg-background/60'}`}>
                        <div className="flex items-center justify-between">
                          <code className="font-mono text-xs font-medium text-foreground">{v.key}</code>
                          {v.win && <Badge variant="positive">Winner</Badge>}
                        </div>
                        <div className="mt-3 flex items-baseline gap-3">
                          <span className="text-[28px] font-normal tracking-tight tabular-nums">{v.rate}</span>
                          <span className={`font-mono text-xs ${v.win ? 'text-positive' : 'text-subtle'}`}>{v.lift}</span>
                        </div>
                        <div className="mt-3 space-y-1.5">
                          <div className="flex justify-between text-[11px] text-muted">
                            <span>Chance to beat control</span>
                            <span className="font-mono text-foreground tabular-nums">{v.bayes}%</span>
                          </div>
                          <div className="h-1.5 overflow-hidden rounded-full bg-secondary">
                            <div
                              className={`h-full rounded-full transition-all duration-500 ${v.win ? 'bg-primary' : 'bg-muted/40'}`}
                              style={{ width: `${v.bayes}%` }}
                            />
                          </div>
                          <div className="flex justify-between pt-1 font-mono text-[10px] text-subtle">
                            <span>{v.users} users</span>
                            <span>p-value: {v.pval}</span>
                          </div>
                        </div>
                      </div>
                    ))}
                  </div>
                </div>
              )}

              {/* TAB 4: ERRORS & SQL */}
              {previewTab === 'errors' && (
                <div key="errors" className="pane-in grid gap-4 md:grid-cols-2">
                  <div className="rounded-xl border border-border bg-background/60 p-4 space-y-3">
                    <div className="flex items-center justify-between">
                      <Badge variant="negative">TypeError</Badge>
                      <span className="font-mono text-[10.5px] text-subtle">release v2.8.1 · 48 events</span>
                    </div>
                    <div className="font-mono text-xs text-foreground">
                      Cannot read properties of undefined (reading &apos;tier&apos;)
                    </div>
                    <div className="rounded-lg bg-secondary/60 p-3 space-y-1.5">
                      <div className="text-[10px] uppercase tracking-wider text-subtle">Active flag correlation</div>
                      <div className="flex items-center justify-between font-mono text-[11px]">
                        <span className="text-foreground">checkout-v2 = treatment</span>
                        <span className="text-negative">94% of errors</span>
                      </div>
                      <div className="h-1.5 overflow-hidden rounded-full bg-surface">
                        <div className="h-full w-[94%] rounded-full bg-negative/80" />
                      </div>
                    </div>
                  </div>

                  <div className="rounded-xl border border-border bg-background/60 p-4 font-mono text-[11px]">
                    <div className="mb-2 flex items-center justify-between text-subtle">
                      <span className="flex items-center gap-1.5"><Database className="h-3 w-3" /> Read-only SQLite</span>
                      <span>1.4 ms</span>
                    </div>
                    <pre className="rounded-lg bg-surface p-2.5 text-foreground/90 overflow-x-auto border border-border/60">
{`SELECT event_name, COUNT(*) AS total
FROM events
GROUP BY event_name
ORDER BY total DESC LIMIT 3;`}
                    </pre>
                    <div className="mt-2.5 space-y-1 text-[11px]">
                      {[
                        ['$pageview', '184,020'],
                        ['$feature_flag_called', '62,418'],
                        ['deploy_succeeded', '9,842'],
                      ].map(([k, v]) => (
                        <div key={k} className="flex justify-between rounded px-2 py-1 bg-surface/60">
                          <span className="text-primary">{k}</span>
                          <span className="tabular-nums text-foreground">{v}</span>
                        </div>
                      ))}
                    </div>
                  </div>
                </div>
              )}
            </SquircleFrame>
          </div>
        </div>
      </section>

      {/* ASYMMETRIC BENTO ARCHITECTURE GRID */}
      <section className="py-20">
        <div className="mx-auto max-w-6xl px-5 sm:px-8">
          <div className="max-w-xl">
            <span className="font-mono text-[11px] uppercase tracking-wider text-primary">Architecture</span>
            <h2 className="mt-2 text-3xl font-normal tracking-[-0.025em] sm:text-4xl">
              Everything PostHog does. None of the infra tax.
            </h2>
          </div>

          <div className="mt-10 grid gap-4 md:grid-cols-6">
            {/* Big Bento 1: Single Binary */}
            <SquircleFrame elevated={false} className="md:col-span-4" innerClassName="p-6 h-full flex flex-col justify-between gap-6">
              <div>
                <h3 className="text-lg font-normal text-foreground">One static 14.7 MB Go binary</h3>
                <p className="mt-1.5 max-w-md text-xs leading-relaxed text-muted">
                  Embeds the React dashboard, browser SDK, self-hosted <code className="text-foreground">rrweb.js</code>, SQLite WAL engine, SSE broker, and Bayesian stats math in a single container.
                </p>
              </div>
              <div className="space-y-2.5 font-mono text-[11px]">
                <div>
                  <div className="mb-1 flex justify-between"><span className="text-foreground">Traction (Go + SQLite WAL)</span><span className="text-positive">14.7 MB · ~30 MB RAM</span></div>
                  <div className="h-2.5 rounded-full bg-secondary overflow-hidden"><div className="h-full w-[8%] rounded-full bg-primary" /></div>
                </div>
                <div>
                  <div className="mb-1 flex justify-between"><span className="text-muted">Typical stack (Kafka + ClickHouse + Redis + Postgres)</span><span className="text-subtle">8+ containers · 8–16 GB RAM</span></div>
                  <div className="h-2.5 rounded-full bg-secondary overflow-hidden"><div className="h-full w-full rounded-full bg-muted/30" /></div>
                </div>
              </div>
            </SquircleFrame>

            {/* Bento 2: Real-time SSE */}
            <SquircleFrame elevated={false} className="md:col-span-2" innerClassName="p-6 h-full flex flex-col justify-between gap-4">
              <div className="inline-flex h-9 w-9 items-center justify-center rounded-xl bg-primary/12 text-primary">
                <Zap className="h-4 w-4" />
              </div>
              <div>
                <h3 className="text-base font-normal text-foreground">Kill switches in &lt; 100ms</h3>
                <p className="mt-1.5 text-xs leading-relaxed text-muted">
                  SSE push updates connected PaaS services instantly, backed by ETag polling and atomic disk snapshots when offline.
                </p>
              </div>
            </SquircleFrame>

            {/* Bento 3: Native A/B */}
            <SquircleFrame elevated={false} className="md:col-span-2" innerClassName="p-6 h-full flex flex-col justify-between gap-4">
              <div className="inline-flex h-9 w-9 items-center justify-center rounded-xl bg-positive/12 text-positive">
                <FlaskConical className="h-4 w-4" />
              </div>
              <div>
                <h3 className="text-base font-normal text-foreground">No data warehouse needed</h3>
                <p className="mt-1.5 text-xs leading-relaxed text-muted">
                  Unlike GrowthBook, experiments read directly from Traction&apos;s own SQLite events with SRM checks and guardrail auto-stop.
                </p>
              </div>
            </SquircleFrame>

            {/* Bento 4: Identity & Privacy */}
            <SquircleFrame elevated={false} className="md:col-span-2" innerClassName="p-6 h-full flex flex-col justify-between gap-4">
              <div className="inline-flex h-9 w-9 items-center justify-center rounded-xl bg-secondary text-foreground">
                <ShieldCheck className="h-4 w-4" />
              </div>
              <div>
                <h3 className="text-base font-normal text-foreground">Cookieless + B2B Groups</h3>
                <p className="mt-1.5 text-xs leading-relaxed text-muted">
                  Start cookieless with zero consent banners, or merge anonymous IDs into unified persons and B2B tenant groups on login.
                </p>
              </div>
            </SquircleFrame>

            {/* Bento 5: Observability */}
            <SquircleFrame elevated={false} className="md:col-span-2" innerClassName="p-6 h-full flex flex-col justify-between gap-4">
              <div className="inline-flex h-9 w-9 items-center justify-center rounded-xl bg-negative/12 text-negative">
                <Activity className="h-4 w-4" />
              </div>
              <div>
                <h3 className="text-base font-normal text-foreground">Flags linked to errors</h3>
                <p className="mt-1.5 text-xs leading-relaxed text-muted">
                  Every exception groups by fingerprint, links to its session replay, and surfaces which feature flag variant triggered it.
                </p>
              </div>
            </SquircleFrame>
          </div>
        </div>
      </section>

      {/* COMPARISON TABLE */}
      <section id="compare" className="py-20 scroll-mt-16">
        <div className="mx-auto max-w-6xl px-5 sm:px-8">
          <div className="max-w-xl">
            <span className="font-mono text-[11px] uppercase tracking-wider text-primary">Comparison</span>
            <h2 className="mt-2 text-3xl font-normal tracking-[-0.025em] sm:text-4xl">
              Built to combine the best of every tool.
            </h2>
          </div>

          <SquircleFrame elevated={false} className="mt-8" innerClassName="overflow-x-auto">
            <table className="w-full min-w-[680px] text-left text-xs">
              <thead>
                <tr className="border-b border-border text-[11px] font-medium text-muted">
                  <th className="px-5 py-3.5 font-normal">Capability</th>
                  <th className="px-4 py-3.5 text-center font-medium text-primary">Traction</th>
                  <th className="px-4 py-3.5 text-center font-normal">PostHog</th>
                  <th className="px-4 py-3.5 text-center font-normal">GrowthBook</th>
                  <th className="px-4 py-3.5 text-center font-normal">Unleash</th>
                  <th className="px-4 py-3.5 text-center font-normal">LaunchDarkly</th>
                </tr>
              </thead>
              <tbody className="divide-y divide-border/70">
                {COMPARE.map((row) => (
                  <tr key={row.feature} className="hover:bg-secondary/30 transition-colors">
                    <td className="px-5 py-3.5 text-foreground/90">{row.feature}</td>
                    {[row.traction, row.posthog, row.growthbook, row.unleash, row.ld].map((ok, i) => (
                      <td key={i} className="px-4 py-3.5 text-center">
                        {ok ? (
                          <span className={`inline-flex h-5 w-5 items-center justify-center rounded-full ${i === 0 ? 'bg-primary/15 text-primary' : 'bg-secondary text-foreground/70'}`}>
                            <Check className="h-3 w-3" />
                          </span>
                        ) : (
                          <Minus className="mx-auto h-3.5 w-3.5 text-subtle/40" />
                        )}
                      </td>
                    ))}
                  </tr>
                ))}
              </tbody>
            </table>
          </SquircleFrame>
        </div>
      </section>

      {/* MULTI-SDK SHOWCASE */}
      <section id="sdk" className="py-20 scroll-mt-16">
        <div className="mx-auto grid max-w-6xl items-center gap-10 px-5 sm:px-8 lg:grid-cols-12">
          <div className="lg:col-span-5">
            <span className="font-mono text-[11px] uppercase tracking-wider text-primary">SDK Ecosystem</span>
            <h2 className="mt-2 text-3xl font-normal tracking-[-0.025em] sm:text-4xl">
              Zero-flicker UI. Microsecond backend flags.
            </h2>
            <p className="mt-3 text-sm leading-relaxed text-muted">
              Same deterministic FNV-1a 10,000-bucket evaluator across browser, React SSR, Node/TypeScript, and Go—with atomic disk snapshots so your app never blocks if Traction restarts.
            </p>
            <div className="mt-6 flex flex-wrap gap-1.5">
              {([
                ['script', 'Browser JS'],
                ['react', '@traction/react'],
                ['node', 'Node / TS'],
                ['go', 'Go SDK'],
              ] as const).map(([id, label]) => (
                <button
                  key={id}
                  type="button"
                  onClick={() => setSdkTab(id)}
                  className={`rounded-full px-3 py-1.5 text-xs font-medium transition-all ${
                    sdkTab === id
                      ? 'bg-foreground text-background shadow-pill'
                      : 'border border-border bg-surface text-muted hover:text-foreground'
                  }`}
                >
                  {label}
                </button>
              ))}
            </div>
          </div>

          <div className="lg:col-span-7">
            <SquircleFrame
              elevated={false}
              header={
                <div className="flex items-center justify-between text-[11px] font-mono text-subtle">
                  <span>{SDK_SNIPPETS[sdkTab].file}</span>
                  <div className="flex items-center gap-2">
                    <span className="hidden sm:inline">{SDK_SNIPPETS[sdkTab].note}</span>
                    <CopyButton text={SDK_SNIPPETS[sdkTab].code} label="Copy snippet" />
                  </div>
                </div>
              }
              innerClassName="p-5"
            >
              <pre key={sdkTab} className="pane-in overflow-x-auto font-mono text-[11.5px] leading-relaxed text-foreground/90">
                <code>{SDK_SNIPPETS[sdkTab].code}</code>
              </pre>
            </SquircleFrame>
          </div>
        </div>
      </section>

      {/* PRICING */}
      <section id="pricing" className="py-20 scroll-mt-16">
        <div className="mx-auto max-w-6xl px-5 sm:px-8">
          <div className="flex flex-col items-start justify-between gap-4 sm:flex-row sm:items-end">
            <div>
              <span className="font-mono text-[11px] uppercase tracking-wider text-primary">Pricing</span>
              <h2 className="mt-2 text-3xl font-normal tracking-[-0.025em] sm:text-4xl">
                Free to self-host forever.
              </h2>
            </div>

            <div className="seg-group">
              <button
                type="button"
                onClick={() => setYearly(false)}
                className={`seg-pill ${!yearly ? 'seg-pill-active' : 'seg-pill-idle'}`}
              >
                Monthly
              </button>
              <button
                type="button"
                onClick={() => setYearly(true)}
                className={`seg-pill ${yearly ? 'seg-pill-active' : 'seg-pill-idle'}`}
              >
                Yearly <span className="text-primary font-mono text-[10px]">-20%</span>
              </button>
            </div>
          </div>

          <div className="mt-10 grid gap-4 md:grid-cols-3">
            {PLANS.map((plan) => {
              const price = yearly ? plan.yearly : plan.monthly;
              return (
                <SquircleFrame
                  key={plan.id}
                  elevated={plan.highlight}
                  header={
                    <div className="flex items-center justify-between text-xs">
                      <span className="font-medium text-foreground">{plan.name}</span>
                      {plan.highlight && <Badge variant="primary">Recommended</Badge>}
                    </div>
                  }
                  innerClassName="p-5 flex flex-col justify-between h-full"
                >
                  <div>
                    <div className="flex items-baseline gap-1">
                      <span className="text-4xl font-normal tracking-tight tabular-nums text-foreground">
                        ${price}
                      </span>
                      <span className="text-xs text-subtle">/ month</span>
                    </div>
                    <p className="mt-2 text-xs leading-relaxed text-muted">{plan.desc}</p>
                    <ul className="mt-5 space-y-2 border-t border-border pt-4 text-xs text-muted">
                      {plan.features.map((feat) => (
                        <li key={feat} className="flex items-center gap-2">
                          <Check className="h-3.5 w-3.5 shrink-0 text-primary" />
                          <span>{feat}</span>
                        </li>
                      ))}
                    </ul>
                  </div>
                  <Button
                    variant={plan.highlight ? 'default' : 'secondary'}
                    className="mt-6 w-full rounded-xl"
                    asChild
                  >
                    <Link to="/signup">{plan.cta}</Link>
                  </Button>
                </SquircleFrame>
              );
            })}
          </div>
        </div>
      </section>

      {/* CLOSING FOOTER */}
      <footer className="relative mt-8 overflow-hidden border-t border-border py-16">
        <ShaderBackdrop
          alpha={theme === 'dark' ? 0.35 : 0.25}
          className="pointer-events-none absolute inset-x-0 bottom-0 h-80 w-full"
        />
        <div className="relative mx-auto flex max-w-6xl flex-col items-center justify-between gap-6 px-5 text-center sm:flex-row sm:px-8 sm:text-left">
          <div>
            <BrandLogo size="md" />
            <p className="mt-2 text-xs text-muted">
              Lightweight Product Analytics, Feature Flags Pro &amp; Experiments in one Go binary.
            </p>
          </div>
          <div className="flex items-center gap-4 text-xs text-muted">
            <Link to="/login" className="hover:text-foreground">Sign in</Link>
            <Link to="/signup" className="hover:text-foreground">Get started</Link>
            <a href="/healthz" className="font-mono hover:text-foreground">/healthz</a>
          </div>
        </div>
      </footer>
    </div>
  );
}
