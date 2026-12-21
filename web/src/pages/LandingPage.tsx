import { useMemo, useState } from 'react';
import { Link } from 'react-router-dom';
import type { WebAnalyticsReport } from '@/lib/api';
import { INSTALL_METHODS, installSteps, type InstallMethod } from '@/lib/install';
import sampleReport from '@/lib/sample-report.json';
import { cn } from '@/lib/utils';
import { useApp } from '@/context/AppContext';
import { BrandLogo } from '@/components/BrandLogo';
import { CodeBlock } from '@/components/CodeBlock';
import { Ramp } from '@/components/Ramp';
import { WebReport } from '@/components/WebReport';
import { Badge } from '@/components/ui/badge';
import { Button } from '@/components/ui/button';
import { Tabs } from '@/components/ui/page';
import { Slider } from '@/components/ui/slider';
import { Switch } from '@/components/ui/switch';

const REPO = 'https://github.com/bytewave-technology/traction';
const WRAP = 'mx-auto w-full max-w-[1240px] px-5 sm:px-8';
const H2 = 'text-[clamp(30px,3.6vw,46px)] font-semibold leading-[1.06] tracking-[-0.028em]';

export function LandingPage() {
  const { user } = useApp();
  const start = user ? '/app' : '/signup';

  return (
    <div className="min-h-dvh overflow-x-clip bg-background text-base">
      <Hero signedIn={Boolean(user)} start={start} />
      <Inside />
      <Rollout />
      <Break />
      <Install />
      <Run />
      <Pricing start={start} />
      <footer className="border-t border-border">
        <div className={cn(WRAP, 'flex flex-wrap items-center justify-between gap-x-8 gap-y-4 py-8 text-sm text-muted')}>
          <BrandLogo size="sm" />
          <nav className="flex gap-6">
            <a className="hover:text-foreground" href={REPO}>GitHub</a>
            <a className="hover:text-foreground" href="#install">Install</a>
            <Link className="hover:text-foreground" to={user ? '/app' : '/login'}>{user ? 'Open the app' : 'Sign in'}</Link>
          </nav>
        </div>
      </footer>
    </div>
  );
}

function Hero({ signedIn, start }: { signedIn: boolean; start: string }) {
  return (
    <div className="relative">
      <Ramp className="absolute inset-x-0 top-[76px] hidden h-[860px] w-full md:block" />
      <header className={cn(WRAP, 'relative flex h-[76px] items-center justify-between')}>
        <BrandLogo />
        <nav className="flex items-center gap-1 text-sm">
          <a className="hidden rounded-lg px-3 py-2 text-muted hover:text-foreground sm:block" href="#install">Install</a>
          <a className="hidden rounded-lg px-3 py-2 text-muted hover:text-foreground sm:block" href="#pricing">Pricing</a>
          <a className="hidden rounded-lg px-3 py-2 text-muted hover:text-foreground sm:block" href={REPO}>GitHub</a>
          {!signedIn && <Link className="rounded-lg px-3 py-2 text-muted hover:text-foreground" to="/login">Sign in</Link>}
          <Button asChild><Link to={start}>{signedIn ? 'Open the app' : 'Create account'}</Link></Button>
        </nav>
      </header>

      <div className={cn(WRAP, 'relative')}>
        <div className="max-w-[700px] pt-14 md:pt-[72px]">
          <h1 className="text-[clamp(44px,6.1vw,84px)] font-semibold leading-[0.98] tracking-[-0.04em]">
            Product analytics that fits in one file
          </h1>
          <p className="mt-6 max-w-[430px] text-lg text-muted">
            Analytics, replays, feature flags, experiments and errors in a 16 MB program that runs on your own server.
          </p>
          <div className="mt-8 flex flex-wrap gap-3">
            <Button size="lg" asChild><Link to={start}>{signedIn ? 'Open the app' : 'Create account'}</Link></Button>
            <Button size="lg" variant="secondary" asChild><a href="#run">Run it yourself</a></Button>
          </div>
        </div>
      </div>

      <div className="relative mt-14 md:mt-[88px]">
        <Ramp className="absolute inset-x-0 -top-10 h-[420px] w-full md:hidden" />
        <div className={cn(WRAP, 'relative')}>
          <div className="rounded-2xl bg-surface-elevated p-2.5 shadow-card-lg sm:p-4">
            <WebReport report={sampleReport as unknown as WebAnalyticsReport} compact height={230} />
          </div>
          <p className="mt-4 text-sm text-muted">
            This is the real overview screen, showing the sample project that comes with Traction. Pick another number to change the chart.
          </p>
        </div>
      </div>
    </div>
  );
}

const TOOLS: { title: string; items: [string, string][] }[] = [
  {
    title: 'Understand',
    items: [
      ['Web analytics', 'Visitors, pages and sources, with no cookies unless you turn them on'],
      ['Trends', 'Count any event, by person or by workspace, split by any property'],
      ['Funnels', 'Where people stop on the way to what you want them to do'],
      ['Retention and paths', 'Who comes back, and what they do next'],
      ['SQL', 'Ask your own question of the same data'],
    ],
  },
  {
    title: 'Ship',
    items: [
      ['Feature flags', 'Rules by plan, country or anything else you know about a person'],
      ['Experiments', 'Split people in two and read whether the change worked'],
      ['Surveys', 'Ask people inside the product, at the moment that matters'],
    ],
  },
  {
    title: 'Fix',
    items: [
      ['Session replay', 'Watch the visit, with the console and the network beside it'],
      ['Errors', 'Grouped, with the original line of code and the flags that were on'],
    ],
  },
];

function Inside() {
  return (
    <section className={cn(WRAP, 'py-24 md:py-32')}>
      <h2 className={cn(H2, 'max-w-[15em]')}>Everything reads the same events, so one answer leads to the next</h2>
      <div className="mt-14 grid gap-x-16 gap-y-12 md:grid-cols-[1.15fr_1fr]">
        <Tools {...TOOLS[0]} />
        <div className="space-y-12">
          <Tools {...TOOLS[1]} />
          <Tools {...TOOLS[2]} />
        </div>
      </div>
    </section>
  );
}

function Tools({ title, items }: { title: string; items: [string, string][] }) {
  return (
    <div>
      <h3 className="text-xl text-accent">{title}</h3>
      <dl className="mt-3">
        {items.map(([name, text]) => (
          <div key={name} className="border-t border-border py-3.5">
            <dt className="font-semibold">{name}</dt>
            <dd className="text-muted">{text}</dd>
          </div>
        ))}
      </dl>
    </div>
  );
}

const PEOPLE = 240;

/** Where a person falls between 0 and 100% of a flag. The same sum the server
 *  and the SDKs do (FNV-1a), so the dots behave as people would. */
function place(flag: string, person: string): number {
  let h = 14695981039346656037n;
  for (const b of new TextEncoder().encode(`${flag}:${person}`)) h = ((h ^ BigInt(b)) * 1099511628211n) & 0xffffffffffffffffn;
  return Number(h % 10000n) / 100;
}

function Rollout() {
  const [share, setShare] = useState(25);
  const places = useMemo(() => Array.from({ length: PEOPLE }, (_, i) => place('new-editor', `person_${i}`)), []);
  const on = places.filter((p) => p < share).length;

  return (
    <section className="bg-[#2f56e0] text-white">
      <div className={cn(WRAP, 'grid items-center gap-x-16 gap-y-12 py-20 md:grid-cols-[1fr_1.25fr] md:py-28')}>
        <div>
          <h2 className={H2}>Give it to a few people first</h2>
          <p className="mt-5 max-w-[26em] text-lg text-white/85">
            Put new work behind a flag and choose how many people get it. Whoever has it keeps it as the share grows.
          </p>
          <div className="mt-10 max-w-[420px]">
            <div className="flex items-baseline justify-between">
              <span className="font-medium">Share of people</span>
              <span className="text-2xl font-semibold">{share}%</span>
            </div>
            <Slider
              aria-label="Share of people who get the feature"
              value={[share]}
              onValueChange={([v]) => setShare(v)}
              max={100}
              step={1}
              className="mt-3 h-8 [&>span:first-child>span]:bg-white [&>span:first-child]:bg-white/30 [&_[role=slider]]:h-6 [&_[role=slider]]:w-6 [&_[role=slider]]:border-white [&_[role=slider]]:outline-white"
            />
            <p className="mt-3 text-sm tabular-nums text-white/85">{on} of these {PEOPLE} people get the new editor</p>
          </div>
        </div>
        <div className="grid grid-cols-[repeat(16,1fr)] gap-[7px] sm:grid-cols-[repeat(20,1fr)] sm:gap-2.5" aria-hidden="true">
          {places.map((p, i) => (
            <span
              key={i}
              className={cn('aspect-square rounded-full transition-[background-color,transform] duration-300', p < share ? 'bg-white' : 'scale-[0.42] bg-white/60')}
            />
          ))}
        </div>
      </div>
    </section>
  );
}

function Break() {
  const [on, setOn] = useState(true);
  return (
    <section className={cn(WRAP, 'grid items-center gap-x-16 gap-y-12 py-24 md:grid-cols-[1.25fr_1fr] md:py-32')}>
      <div className="order-2 overflow-hidden rounded-xl border border-border-strong md:order-1">
        <div className="p-5 sm:p-6">
          <div className="flex items-center justify-between gap-4">
            <span className="font-semibold text-negative">TypeError</span>
            <span className="text-sm text-muted">62 people, 64 times</span>
          </div>
          <p className="mt-1 text-lg font-medium">Cannot read properties of undefined (reading ‘blocks’)</p>
          <pre className="mt-4 overflow-x-auto text-xs leading-6 text-muted" tabIndex={0}>
            <span className="text-foreground">renderBlocks  src/editor/BlockTree.tsx:148</span>{'\n'}
            {'render        src/app/ErrorBoundary.tsx:40'}
          </pre>
        </div>
        <div className="flex items-center gap-4 border-t border-border bg-surface-elevated p-5 sm:px-6">
          <Switch checked={on} onCheckedChange={setOn} aria-label="new-editor" />
          <div className="min-w-0">
            <div className="flex items-center gap-2 font-medium">
              new-editor {on && <Badge>On when it broke</Badge>}
            </div>
            <div className="text-sm text-muted" aria-live="polite">
              {on ? 'Turn it off to give everyone the old editor back.' : 'Off for everyone. Nothing had to be released.'}
            </div>
          </div>
        </div>
      </div>
      <div className="order-1 md:order-2">
        <h2 className={H2}>When it breaks, you know which change did it</h2>
        <p className="mt-5 max-w-[28em] text-lg text-muted">
          Each error keeps the flags that were on and the replay of the visit. Turn the flag off, watch what happened, then fix it without a hurry.
        </p>
      </div>
    </section>
  );
}

function Install() {
  const [method, setMethod] = useState<InstallMethod>('html');
  return (
    <section id="install" className="scroll-mt-6 border-t border-border bg-surface-elevated">
      <div className={cn(WRAP, 'grid gap-x-16 gap-y-10 py-24 md:grid-cols-[1fr_1.5fr] md:py-32')}>
        <div>
          <h2 className={H2}>One line of code, or a new address for PostHog</h2>
          <p className="mt-5 max-w-[26em] text-lg text-muted">
            The script is 9 KB. If your app already uses a PostHog SDK, keep it and point it here: events, flags and groups all work.
          </p>
        </div>
        <div className="min-w-0">
          <Tabs label="Ways to install" value={method} onChange={setMethod} tabs={INSTALL_METHODS} />
          <div className="mt-5 space-y-5">
            {installSteps(method, 'https://traction.example.com', 'pk_your_key').map((s) => (
              <div key={s.text}>
                <p className="mb-2.5">{s.text}</p>
                <CodeBlock code={s.code} file={s.file} wrap={method === 'agent'} className="bg-surface" />
              </div>
            ))}
          </div>
        </div>
      </div>
    </section>
  );
}

function Run() {
  return (
    <section id="run" className={cn(WRAP, 'grid scroll-mt-6 gap-x-16 gap-y-10 py-24 md:grid-cols-[1fr_1.5fr] md:py-32')}>
      <div>
        <h2 className={H2}>Small enough to forget it is running</h2>
        <p className="mt-5 max-w-[26em] text-lg text-muted">
          One process and one SQLite file. Back it up from the settings, and upgrade it by replacing the program.
        </p>
      </div>
      <div className="min-w-0 space-y-5">
        <div>
          <p className="mb-2.5">See it with sample data. It opens at localhost:8080 and leaves nothing behind.</p>
          <CodeBlock file="Terminal" code={`docker build -t traction ${REPO}.git\ndocker run --rm -p 8080:8080 traction demo`} />
        </div>
        <div>
          <p className="mb-2.5">Keep it, with the data in a volume.</p>
          <CodeBlock file="Terminal" code={'docker run -d -p 8080:8080 -v traction_data:/data traction'} />
        </div>
        <p className="text-muted">
          The sample project, with two months of a small product’s data, runs in about 100 MB of memory. PostHog’s guide to hosting it yourself{' '}
          <a className="link" href="https://posthog.com/docs/self-host">asks for 16 GB</a>.
        </p>
      </div>
    </section>
  );
}

const PLANS = [
  { name: 'Your server', price: 'Free', note: 'All of it, on a machine you run', limits: ['No limit on events', 'No limit on replays', 'No limit on projects', 'Data kept as long as you like'], run: true },
  { name: 'Free', price: '$0', note: 'We run it for you', limits: ['100,000 events a month', '500 replays a month', '1 project', 'Data kept 30 days'] },
  { name: 'Pro', price: '$19', note: 'A month, or $15 paid yearly', limits: ['1 million events a month', '5,000 replays a month', '5 projects', 'Data kept 1 year'] },
  { name: 'Team', price: '$49', note: 'A month, or $39 paid yearly', limits: ['5 million events a month', '25,000 replays a month', 'No limit on projects', 'Data kept 2 years'] },
];

function Pricing({ start }: { start: string }) {
  return (
    <section id="pricing" className="scroll-mt-6 border-t border-border">
      <div className={cn(WRAP, 'py-24 md:py-32')}>
        <h2 className={H2}>Every plan has every tool</h2>
        <div className="mt-12 grid gap-x-10 gap-y-12 sm:grid-cols-2 lg:grid-cols-4">
          {PLANS.map((p) => (
            <div key={p.name} className="flex flex-col border-t-[3px] border-primary pt-5">
              <h3 className="text-lg">{p.name}</h3>
              <div className="mt-3 text-[40px] font-semibold leading-none tracking-[-0.03em]">{p.price}</div>
              <p className="mt-2 text-sm text-muted">{p.note}</p>
              <ul className="mb-7 mt-6 space-y-2">
                {p.limits.map((l) => <li key={l}>{l}</li>)}
              </ul>
              <Button className="mt-auto self-start" variant={p.run ? 'default' : 'secondary'} asChild>
                {p.run ? <a href="#run">Run it yourself</a> : <Link to={start}>{p.price === '$0' ? 'Create account' : `Start with ${p.name}`}</Link>}
              </Button>
            </div>
          ))}
        </div>
      </div>
    </section>
  );
}
