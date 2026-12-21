import { useMemo } from 'react';
import { Link, useNavigate } from 'react-router-dom';
import { AlertTriangle, ArrowLeft, Flag, MoreHorizontal, Pause, Play, Rocket, Square, Trash2 } from 'lucide-react';
import { toast } from 'sonner';
import { api, type Experiment, type ExperimentResultsResponse, type VariantComparison } from '@/lib/api';
import { useInvalidate, useProjectQuery } from '@/lib/query';
import { useProjectPath, useUrlState } from '@/lib/url';
import { cn, countryName, formatBucket, formatDate, plural } from '@/lib/utils';
import { useApp } from '@/context/AppContext';
import { Legend, seriesColor, TimeChart } from '@/components/charts/TimeChart';
import { Badge, Card } from '@/components/ui/badge';
import { Button } from '@/components/ui/button';
import { useConfirm } from '@/components/ui/confirm';
import { Select } from '@/components/ui/input';
import { DropdownMenu, DropdownMenuContent, DropdownMenuItem, DropdownMenuLabel, DropdownMenuSeparator, DropdownMenuTrigger } from '@/components/ui/menu';
import { ErrorState, errorMessage, SkeletonRows } from '@/components/ui/page';
import { changeRange, formatChance, formatChange, formatResult, hasEnough, STATUS, variantName, variantTone, verdict, type MetricResult, type Tone } from './shared';

const BREAKDOWNS: Record<string, string> = { device_type: 'device', country: 'country', utm_source: 'campaign source' };
const TEXT: Record<Tone, string> = { default: 'text-foreground', positive: 'text-positive', negative: 'text-negative', warning: 'text-warning' };
const FILL: Record<Tone, string> = { default: 'bg-subtle', positive: 'bg-positive', negative: 'bg-negative', warning: 'bg-warning' };

export function ExperimentDetail({ experiment: exp }: { experiment: Experiment }) {
  const { currentProject } = useApp();
  const path = useProjectPath();
  const navigate = useNavigate();
  const confirm = useConfirm();
  const invalidate = useInvalidate();
  const [breakdown, setBreakdown] = useUrlState<string>('by', '');
  const envs = useProjectQuery(['environments'], (pid) => api.listEnvironments(pid));
  const env = envs.data?.environments.find((e) => e.id === exp.environment_id);
  const flags = useProjectQuery(['flags', exp.environment_id, ''], (pid) => api.listFlags(pid, exp.environment_id));
  const flag = flags.data?.flags.find((f) => f.id === exp.flag_id);
  const q = useProjectQuery(['experiment-results', exp.id, breakdown], (pid) => api.experimentResults(pid, exp.id, breakdown), {
    refetchInterval: exp.status === 'running' ? 60_000 : false,
  });
  const flagName = exp.flag_key ?? flag?.key ?? 'its flag';
  const envName = env?.name ?? 'this environment';

  const act = async (work: () => Promise<unknown>, done: string) => {
    try {
      await work();
      await Promise.all([invalidate('experiments'), invalidate('experiment-results'), invalidate('flags')]);
      toast.success(done);
      return true;
    } catch (e) {
      toast.error(errorMessage(e));
      return false;
    }
  };
  const action = (name: 'start' | 'pause' | 'conclude' | 'ship', body?: Record<string, unknown>) => () => api.experimentAction(currentProject!.id, exp.id, name, body);

  const start = async () => {
    const split = exp.variants.map((v) => `${v.name || v.key} ${Math.round(v.weight_bps / 100)}%`).join(', ');
    const ok = await confirm({
      title: exp.status === 'paused' ? 'Continue this experiment?' : 'Start this experiment?',
      description: `Turns on the flag “${flagName}” in ${envName} and splits people: ${split}. This replaces the share of people the flag has now.`,
      action: exp.status === 'paused' ? 'Continue' : 'Start experiment',
      destructive: false,
    });
    if (ok) await act(action('start'), 'The experiment is running');
  };
  const end = async () => {
    const ok = await confirm({
      title: 'End without shipping a version?',
      description: `Counting stops now. The flag “${flagName}” stays as it is, so people keep the version they have until you change it.`,
      action: 'End experiment',
      destructive: false,
    });
    if (ok) await act(action('conclude'), 'The experiment has ended');
  };
  const ship = async (key: string) => {
    const name = variantName(exp, key);
    const early = q.data && exp.status === 'running' && !hasEnough(q.data) ? ' It has not run for as long as planned, so the result may still change.' : '';
    const ok = await confirm({
      title: `Ship ${name} to everyone?`,
      description: `The flag “${flagName}” gives ${name} to everyone in ${envName} right away, and the experiment ends.${early}`,
      action: `Ship ${name}`,
      destructive: false,
    });
    if (ok) await act(action('ship', { variant_key: key }), `${name} is live for everyone`);
  };
  const remove = async () => {
    if (!(await confirm({ title: `Delete “${exp.name}”?`, description: `Its results are deleted for good. The flag “${flagName}” stays as it is.`, action: 'Delete experiment' }))) return;
    if (await act(() => api.deleteExperiment(currentProject!.id, exp.id), 'Experiment deleted')) navigate(path('experiments'), { replace: true });
  };

  const live = exp.status === 'running' || exp.status === 'paused';
  const answer = q.data && verdict({ ...q.data, experiment: exp });

  return (
    <>
      <Link to={path('experiments')} className="mb-3 inline-flex items-center gap-1.5 text-sm text-muted hover:text-foreground">
        <ArrowLeft className="h-4 w-4" /> Experiments
      </Link>
      <header className="mb-5 flex flex-wrap items-start justify-between gap-x-6 gap-y-3">
        <div className="min-w-0">
          <div className="flex flex-wrap items-center gap-2.5">
            <h1 className="text-xl font-semibold [overflow-wrap:anywhere]">{exp.name}</h1>
            <Badge variant={STATUS[exp.status].tone}>{STATUS[exp.status].label}</Badge>
          </div>
          {exp.hypothesis && <p className="mt-0.5 max-w-2xl text-sm text-muted">{exp.hypothesis}</p>}
        </div>
        <div className="flex flex-wrap items-center gap-2">
          {(exp.status === 'draft' || exp.status === 'paused') && <Button onClick={start}><Play className="h-4 w-4" /> {exp.status === 'paused' ? 'Continue' : 'Start'}</Button>}
          {live && (
            <DropdownMenu>
              <DropdownMenuTrigger asChild><Button variant={answer?.best ? 'default' : 'secondary'}><Rocket className="h-4 w-4" /> Ship a version</Button></DropdownMenuTrigger>
              <DropdownMenuContent>
                <DropdownMenuLabel>Give everyone</DropdownMenuLabel>
                {exp.variants.map((v) => (
                  <DropdownMenuItem key={v.key} onSelect={() => void ship(v.key)}>
                    {v.name || v.key}
                    {answer?.best === v.key && <Badge variant="positive" className="ml-auto">Best</Badge>}
                  </DropdownMenuItem>
                ))}
              </DropdownMenuContent>
            </DropdownMenu>
          )}
          <DropdownMenu>
            <DropdownMenuTrigger asChild><Button variant="ghost" size="icon" title="More"><MoreHorizontal className="h-4 w-4" /></Button></DropdownMenuTrigger>
            <DropdownMenuContent>
              <DropdownMenuItem onSelect={() => navigate(path(`flags/${encodeURIComponent(flagName)}${env ? `?env=${env.key}` : ''}`))}><Flag /> Open the flag</DropdownMenuItem>
              {exp.status === 'running' && <DropdownMenuItem onSelect={() => void act(action('pause'), 'Paused. The flag stays as it is.')}><Pause /> Pause</DropdownMenuItem>}
              {live && <DropdownMenuItem onSelect={() => void end()}><Square /> End without shipping</DropdownMenuItem>}
              <DropdownMenuSeparator />
              <DropdownMenuItem destructive onSelect={() => void remove()}><Trash2 /> Delete</DropdownMenuItem>
            </DropdownMenuContent>
          </DropdownMenu>
        </div>
      </header>

      {exp.status === 'paused' && flag?.config && (
        <Notice>
          {flag.config.enabled
            ? 'The experiment is paused, but the flag is on and still splits people between the versions. Safety checks are off.'
            : 'The experiment is paused and the flag is off, so everyone has the flag’s “off” version.'}
        </Notice>
      )}

      {q.isError && !q.data ? (
        <Card><ErrorState error={q.error} onRetry={q.refetch} /></Card>
      ) : !q.data || !answer ? (
        <Card><SkeletonRows /></Card>
      ) : (
        <div className={cn('space-y-5 transition-opacity', q.isPlaceholderData && 'opacity-60')}>
          <Card className="grid gap-x-10 gap-y-6 p-5 md:grid-cols-[minmax(0,1.6fr)_minmax(0,1fr)]">
            <div>
              <h2 className={cn('text-lg font-semibold', TEXT[answer.tone])}>{answer.title}</h2>
              <p className="mt-1.5 max-w-xl text-sm">{answer.detail}</p>
            </div>
            <div className="space-y-4">
              <Progress label="People" value={q.data.health.total_users} target={exp.min_sample_size} />
              <Progress label="Days" value={q.data.elapsed_days} target={exp.min_days} />
            </div>
          </Card>

          {q.data.srm.mismatch && <SplitWarning exp={exp} results={q.data} />}
          {q.data.metrics.filter((m) => m.has_warning).map((m) => (
            <Notice key={m.metric.id} tone="negative">
              {m.variants.filter((v) => v.is_harmful).map((v) => variantName(exp, v.variant_key)).join(' and ')} makes {m.metric.name} worse, which must not happen.
              {exp.auto_stop_on_guardrail && exp.status === 'paused' && ' The experiment was paused.'}
            </Notice>
          ))}

          {q.data.health.total_users > 0 && q.data.metrics.length > 0 && (
            <section>
              <div className="mb-3 flex flex-wrap items-center justify-between gap-3">
                <h2 className="text-base">Results</h2>
                <Select aria-label="Split results by" value={breakdown} onChange={(e) => setBreakdown(e.target.value || null)} className="w-auto">
                  <option value="">Everyone together</option>
                  {(q.data.health.breakdown_options ?? Object.keys(BREAKDOWNS)).map((b) => <option key={b} value={b}>By {BREAKDOWNS[b] ?? b}</option>)}
                </Select>
              </div>
              <div className="space-y-5">
                {q.data.metrics.map((m) => <MetricCard key={m.metric.id} exp={exp} result={m} breakdown={breakdown} />)}
              </div>
              <HowToRead exp={exp} results={q.data} />
            </section>
          )}

          {q.data.health.total_users > 0 && <Exposures exp={exp} results={q.data} />}

          <Card className="p-5">
            <h2 className="mb-3 text-base">Setup</h2>
            <dl className="grid gap-x-8 gap-y-3 text-sm sm:grid-cols-2 lg:grid-cols-3">
              <Fact label="Flag"><Link className="link" to={path(`flags/${encodeURIComponent(flagName)}${env ? `?env=${env.key}` : ''}`)}>{flagName}</Link></Fact>
              <Fact label="Environment">{envName}</Fact>
              <Fact label="Split">{exp.variants.map((v) => `${v.name || v.key} ${Math.round(v.weight_bps / 100)}%`).join(', ')}</Fact>
              <Fact label="Started">{exp.started_at ? formatDate(exp.started_at) : 'Not yet'}</Fact>
              {exp.ended_at && <Fact label="Ended">{formatDate(exp.ended_at)}</Fact>}
              <Fact label="If a safety metric gets worse">{exp.auto_stop_on_guardrail ? 'Pauses and turns the flag off' : 'Warns here'}</Fact>
              {q.data.health.multiple_exposed > 0 && <Fact label="Left out">{plural(q.data.health.multiple_exposed, 'person', 'people')} who saw more than one version</Fact>}
            </dl>
          </Card>
        </div>
      )}
    </>
  );
}

function Fact({ label, children }: { label: string; children: React.ReactNode }) {
  return <div className="min-w-0"><dt className="text-xs text-muted">{label}</dt><dd className="mt-0.5 [overflow-wrap:anywhere]">{children}</dd></div>;
}

function Notice({ tone = 'warning', children }: { tone?: 'warning' | 'negative'; children: React.ReactNode }) {
  return (
    <div role="status" className={cn('mb-5 flex items-start gap-2.5 rounded-lg px-4 py-3 text-sm', tone === 'negative' ? 'bg-negative/12' : 'bg-warning/12')}>
      <AlertTriangle className={cn('mt-0.5 h-4 w-4 shrink-0', TEXT[tone])} aria-hidden="true" />
      <div className="min-w-0">{children}</div>
    </div>
  );
}

function SplitWarning({ exp, results }: { exp: Experiment; results: ExperimentResultsResponse }) {
  const { observed, expected } = results.srm;
  return (
    <Notice>
      <strong className="font-medium">People are not split as planned.</strong>{' '}
      {exp.variants.map((v, i) => `${v.name || v.key} has ${(observed[i] ?? 0).toLocaleString('en-US')} people and should have about ${Math.round(expected[i] ?? 0).toLocaleString('en-US')}`).join('; ')}.
      {' '}Chance alone almost never does this. Usually one version loses events, loads slower, or sends some people elsewhere before they are counted. Find the cause, then start a new experiment.
    </Notice>
  );
}

function Progress({ label, value, target }: { label: string; value: number; target: number }) {
  const pct = target > 0 ? Math.min(100, (value / target) * 100) : 0;
  return (
    <div>
      <div className="flex items-baseline justify-between text-sm">
        <span className="text-muted">{label}</span>
        <span className="tabular-nums"><span className="font-medium">{value.toLocaleString('en-US')}</span>{target > 0 && <span className="text-muted"> of {target.toLocaleString('en-US')} planned</span>}</span>
      </div>
      {target > 0 && (
        <div className="mt-1.5 h-1.5 overflow-hidden rounded-full bg-secondary">
          <div className={cn('h-full rounded-full', pct >= 100 ? 'bg-positive' : 'bg-primary')} style={{ width: `${pct}%` }} />
        </div>
      )}
    </div>
  );
}

const COLS = 'md:grid md:grid-cols-[minmax(7rem,1.2fr)_4.5rem_5rem_5rem_minmax(11rem,2fr)_8rem] md:items-center md:gap-4';
const ROLE: Record<string, string> = { primary: 'Main metric', secondary: 'Also measured', guardrail: 'Must not get worse' };

function MetricCard({ exp, result, breakdown }: { exp: Experiment; result: MetricResult; breakdown: string }) {
  const { metric, control, variants, role, breakdowns } = result;
  const groups = breakdown && breakdowns ? Object.entries(breakdowns).sort((a, b) => size(b[1]) - size(a[1])) : [];
  const all = [...variants, ...groups.flatMap(([, v]) => v)];
  // One scale for the whole card, cut so that a tiny group can't flatten the rest.
  const reach = Math.max(10, ...variants.flatMap((v) => (changeRange(v) ?? []).map(Math.abs)));
  const span = groups.length ? Math.min(Math.max(reach, ...all.flatMap((v) => (changeRange(v) ?? []).map(Math.abs))), reach * 3) : reach;

  return (
    <Card className="overflow-hidden">
      <div className="flex flex-wrap items-baseline justify-between gap-x-4 gap-y-1 px-5 pb-3 pt-4">
        <h3 className="text-sm font-semibold">{metric.name}</h3>
        <span className="text-xs text-muted">{ROLE[role] ?? role}{metric.direction === 'decrease_is_good' && ', lower is better'}</span>
      </div>
      <div className={cn('hidden px-5 pb-2 text-xs text-muted', COLS)}>
        <span>Version</span><span className="text-right">People</span><span className="text-right">Result</span><span className="text-right">Change</span><span className="text-center">Where the real change likely is</span><span className="text-right">Chance it’s better</span>
      </div>
      <ul>
        <li className={cn('border-t border-border px-5 py-3 text-sm', COLS)}>
          <div className="font-medium">{variantName(exp, control.variant_key)}<span className="block text-xs font-normal text-muted">Compared with this</span></div>
          <Cell label="People">{control.users.toLocaleString('en-US')}</Cell>
          <Cell label="Result">{formatResult(metric, control.rate_or_mean)}</Cell>
        </li>
        {variants.map((v) => <VariantRow key={v.variant_key} name={variantName(exp, v.variant_key)} v={v} result={result} span={span} />)}
      </ul>
      {groups.map(([value, list]) => (
        <div key={value}>
          <div className="border-t border-border bg-surface-elevated px-5 py-2 text-xs font-medium">{value === '(none)' ? 'Unknown' : breakdown === 'country' ? countryName(value) : breakdown === 'device_type' ? value.charAt(0).toUpperCase() + value.slice(1) : value}</div>
          <ul>{list.map((v) => <VariantRow key={v.variant_key} name={variantName(exp, v.variant_key)} v={v} result={result} span={span} showControl />)}</ul>
        </div>
      ))}
      {groups.length > 0 && <p className="border-t border-border px-5 py-3 text-xs text-muted">Small groups differ a lot by chance. Use them for ideas to test, not to pick a winner.</p>}
    </Card>
  );
}

const size = (list: VariantComparison[]) => list.reduce((a, v) => a + v.users, 0);

function Cell({ label, className, children }: { label: string; className?: string; children: React.ReactNode }) {
  return (
    <div className={cn('mt-1 flex justify-between tabular-nums md:mt-0 md:block md:text-right', className)}>
      <span className="text-xs text-muted md:hidden">{label}</span>
      <span>{children}</span>
    </div>
  );
}

function VariantRow({ name, v, result, span, showControl }: { name: string; v: VariantComparison; result: MetricResult; span: number; showControl?: boolean }) {
  const tone = variantTone(v);
  const range = changeRange(v);
  return (
    <li className={cn('border-t border-border px-5 py-3 text-sm', COLS)}>
      <div className="font-medium">
        {name}
        {tone !== 'default' && <Badge variant={tone} className="ml-2">{tone === 'positive' ? 'Better' : 'Worse'}</Badge>}
      </div>
      <Cell label="People">{v.users.toLocaleString('en-US')}</Cell>
      <Cell label="Result">
        {formatResult(result.metric, v.rate_or_mean)}
        {showControl && <span className="block text-xs text-muted">vs {formatResult(result.metric, v.control_rate_or_mean)}</span>}
      </Cell>
      <Cell label="Change" className={cn('font-medium', TEXT[tone])}>{range ? formatChange(v.relative_lift_pct) : '–'}</Cell>
      {range ? <RangeBar range={range} at={v.relative_lift_pct} span={span} tone={tone} /> : <div className="mt-1 text-xs text-muted md:mt-0 md:text-center">Not enough data</div>}
      <Cell label="Chance it’s better" className="font-medium">{range ? formatChance(v.chance_to_beat_control) : '–'}</Cell>
    </li>
  );
}

/** The likely range of the change. The line in the middle is "no change". */
function RangeBar({ range: [lo, hi], at, span, tone }: { range: [number, number]; at: number; span: number; tone: Tone }) {
  const x = (v: number) => 50 + (Math.max(-span, Math.min(span, v)) / span) * 48;
  return (
    <div className="mt-2.5 md:mt-0" role="img" aria-label={`Between ${formatChange(lo)} and ${formatChange(hi)}`}>
      <div className="relative h-5">
        <div className="absolute inset-x-0 top-1/2 h-px bg-border" />
        <div className="absolute inset-y-0 left-1/2 w-px bg-border-strong" />
        <div className={cn('absolute top-1/2 h-2 -translate-y-1/2 rounded-full opacity-35', FILL[tone])} style={{ left: `${x(lo)}%`, width: `${Math.max(1, x(hi) - x(lo))}%` }} />
        <div className={cn('absolute top-1/2 h-3 w-1 -translate-x-1/2 -translate-y-1/2 rounded-full', FILL[tone])} style={{ left: `${x(at)}%` }} />
      </div>
      <div className="text-center text-xs tabular-nums text-muted">{formatChange(lo)} to {formatChange(hi)}</div>
    </div>
  );
}

function HowToRead({ exp, results }: { exp: Experiment; results: ExperimentResultsResponse }) {
  const sure = Math.round((1 - exp.significance_level) * 100);
  return (
    <details className="mt-3 text-sm">
      <summary className="w-fit cursor-pointer text-muted hover:text-foreground">How to read this</summary>
      <div className="mt-3 max-w-2xl space-y-2.5 text-muted">
        <p><strong className="font-medium text-foreground">Change</strong> is how much higher or lower the result is than with {variantName(exp, exp.variants.find((v) => v.is_control)?.key ?? exp.variants[0]?.key ?? '')}.</p>
        <p><strong className="font-medium text-foreground">Where the real change likely is.</strong> Some of any difference is luck. The bar shows the range the real change is in, with {sure}% confidence. If it crosses the middle line, there may be no change at all.</p>
        <p><strong className="font-medium text-foreground">Chance it’s better</strong> is how likely the version is to be really better, given what people did. We call it better from 95%.</p>
        <p>
          <strong className="font-medium text-foreground">p-values</strong>, for those who use them:{' '}
          {results.metrics.flatMap((m) => m.variants.map((v) => `${m.metric.name}, ${variantName(exp, v.variant_key)}: ${v.p_value < 0.0001 ? 'under 0.0001' : v.p_value.toFixed(4)}`)).join('; ')}. Split check: {results.srm.p_value.toFixed(4)}.
        </p>
      </div>
    </details>
  );
}

function Exposures({ exp, results }: { exp: Experiment; results: ExperimentResultsResponse }) {
  const byDay = results.health.exposures_by_day;
  const days = useMemo(() => {
    const keys = Object.keys(byDay ?? {}).sort();
    if (keys.length === 0) return [];
    const out: string[] = [];
    for (let t = Date.parse(keys[0]); t <= Date.parse(keys[keys.length - 1]); t += 86_400_000) out.push(new Date(t).toISOString().slice(0, 10));
    return out;
  }, [byDay]);
  if (days.length < 2) return null;
  const series = exp.variants.map((v, i) => ({ key: v.key, name: v.name || v.key, color: seriesColor(i), values: days.map((d) => byDay[d]?.[v.key] ?? 0) }));
  return (
    <Card className="p-5">
      <div className="mb-4 flex flex-wrap items-center justify-between gap-3">
        <h2 className="text-base">People who saw each version, by day</h2>
        <Legend items={series.map((s) => ({ key: s.key, name: s.name, color: s.color, value: results.health.counts_by_variant?.[s.key]?.toLocaleString('en-US') }))} />
      </div>
      <TimeChart
        labels={days.map((d) => formatBucket(d))}
        tooltipLabels={days.map((d) => formatBucket(d, true))}
        series={series}
        height={200}
        partialLast={exp.status === 'running'}
        label="People who saw each version, by day"
      />
    </Card>
  );
}
