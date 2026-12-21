import { useState } from 'react';
import { ArrowDown, ArrowUp } from 'lucide-react';
import type {
  ChartDisplay, FunnelBreakdownReport, FunnelReport, InsightKind, RetentionReport, SQLResult, TrendSeriesResult, TrendsReport,
} from '@/lib/api';
import { cn, formatBucket, formatDuration, formatNumber, plural } from '@/lib/utils';
import { BarList } from '@/components/charts/BarList';
import { Legend, seriesColor, TimeChart } from '@/components/charts/TimeChart';
import { eventLabel } from './config';
import { breakdownLabel } from './fields';

/** The chart palette has eight colours; more lines go to the table. */
const MAX_LINES = 8;

function Nothing({ children }: { children: React.ReactNode }) {
  return <p className="px-4 py-12 text-center text-sm text-muted">{children}</p>;
}

// --- Trends ---

const seriesKey = (s: TrendSeriesResult) => `${s.label}|${s.breakdown_value ?? ''}`;

function seriesTitle(s: TrendSeriesResult, many: boolean) {
  const name = s.is_formula ? s.name : eventLabel(s.name);
  if (!s.breakdown_value) return many && !s.is_formula ? `${s.label}. ${name}` : name;
  return many ? `${s.is_formula ? name : s.label}: ${s.breakdown_value}` : s.breakdown_value;
}

const PER: Record<string, string> = { total: ' (times)', unique_users: ' (people)', unique_sessions: ' (sessions)' };

/** "B / A" with the events the letters stand for, or what each letter is when they count the same event. */
function spellOut(formula: string, series: TrendSeriesResult[]) {
  const names = new Map(series.filter((s) => !s.is_formula).map((s) => [s.label, eventLabel(s.name)]));
  if (new Set(names.values()).size < names.size) return [...names].map(([l, n]) => `${l} is ${n}${PER[series.find((s) => s.label === l)?.math ?? ''] ?? ''}`).join(', ') + `. ${formula}`;
  return formula.replace(/\b[A-J]\b/gi, (l) => names.get(l.toUpperCase()) ?? l);
}

const change = (now: number, before?: number) => (before ? ((now - before) / before) * 100 : null);

function Change({ value }: { value: number | null }) {
  if (value === null) return null;
  const Arrow = value < 0 ? ArrowDown : ArrowUp;
  return (
    <span className="inline-flex items-center gap-0.5 tabular-nums text-muted">
      {value !== 0 && <Arrow className="h-3 w-3" aria-label={value < 0 ? 'down' : 'up'} />}
      {value === 0 ? 'No change' : `${Math.abs(value).toFixed(1)}%`}
    </span>
  );
}

/** Weeks and months come as their first day: name them for what they are. */
function bucketNames(buckets: string[]) {
  const gap = buckets.length > 1 ? (Date.parse(buckets[1].slice(0, 10)) - Date.parse(buckets[0].slice(0, 10))) / 86_400_000 : 1;
  if (gap >= 28) {
    const months = buckets.map((b) => formatBucket(b.slice(0, 7)));
    return { short: months, long: months };
  }
  return {
    short: buckets.map((b) => formatBucket(b)),
    long: buckets.map((b) => (gap === 7 ? `Week of ${formatBucket(b)}` : formatBucket(b, true))),
  };
}

export function TrendView({ report, display = 'line', height = 260 }: { report: TrendsReport; display?: ChartDisplay; height?: number }) {
  const [table, setTable] = useState(false);
  const [off, setOff] = useState<string[]>([]);

  const current = report.series.filter((s) => !s.compare);
  const previous = new Map(report.series.filter((s) => s.compare).map((s) => [seriesKey(s), s]));
  if (current.length === 0 || (current.every((s) => s.total === 0) && [...previous.values()].every((s) => s.total === 0))) {
    return <Nothing>No events in this period.</Nothing>;
  }

  if (display === 'number') {
    // A formula is what the series were added for.
    const s = current.find((c) => c.is_formula) ?? current[0];
    const before = previous.get(seriesKey(s))?.total;
    return (
      <div className="py-3">
        <div className="text-[44px] font-semibold leading-tight tabular-nums tracking-tight">{formatNumber(s.total)}</div>
        <div className="text-sm text-muted">{s.is_formula ? spellOut(s.name, current) : seriesTitle(s, false)}</div>
        {before !== undefined && (
          <div className="mt-2 flex items-center gap-1.5 text-sm text-muted">
            <Change value={change(s.total, before)} />
            {before ? `from ${formatNumber(before)} in the period before` : 'Nothing in the period before'}
          </div>
        )}
      </div>
    );
  }
  if (display === 'table') return <TrendTable report={report} />;

  const many = new Set(current.map((s) => s.label)).size > 1;
  const lines = current.slice(0, MAX_LINES).map((s, i) => ({ s, key: seriesKey(s), name: seriesTitle(s, many), color: seriesColor(i) }));
  const visible = lines.filter((l) => !off.includes(l.key));
  const values = (s: TrendSeriesResult) => report.buckets.map((b) => s.points[b] ?? 0);
  // With several lines the earlier ones would only tangle: the legend has their change.
  const before = visible.length === 1 ? previous.get(visible[0].key) : undefined;
  const bucket = bucketNames(report.buckets);

  return (
    <div className="space-y-3">
      {table ? (
        <TrendTable report={report} />
      ) : (
        <TimeChart
          label={lines.map((l) => l.name).join(', ')}
          labels={bucket.short}
          tooltipLabels={bucket.long}
          kind={display}
          height={height}
          partialLast
          integers={current.every((s) => Object.values(s.points).every(Number.isInteger))}
          series={[
            ...visible.map((l) => ({ key: l.key, name: l.name, color: l.color, values: values(l.s) })),
            ...(before ? [{ key: 'previous', name: 'Period before', values: values(before), previous: true }] : []),
          ]}
        />
      )}
      <div className="flex flex-wrap items-start justify-between gap-x-6 gap-y-2">
        <Legend
          items={[
            ...lines.map((l) => {
              const pct = change(l.s.total, previous.get(l.key)?.total);
              return {
                key: l.key,
                name: l.name,
                color: l.color,
                off: off.includes(l.key),
                value: formatNumber(l.s.total) + (pct === null ? '' : ` (${pct >= 0 ? '+' : '−'}${Math.abs(pct).toFixed(1)}%)`),
              };
            }),
            ...(before ? [{ key: 'previous', name: 'Period before', color: 'var(--fg-subtle)', dashed: true }] : []),
          ]}
          onToggle={
            lines.length > 1
              ? (key) => key !== 'previous' && setOff((o) => (o.includes(key) ? o.filter((k) => k !== key) : visible.length > 1 ? [...o, key] : o))
              : undefined
          }
        />
        <button type="button" className="link text-xs" onClick={() => setTable(!table)}>
          {table ? 'Show chart' : current.length > MAX_LINES ? `Show table with ${current.length - MAX_LINES} more` : 'Show table'}
        </button>
      </div>
    </div>
  );
}

function TrendTable({ report }: { report: TrendsReport }) {
  const many = new Set(report.series.map((s) => s.label)).size > 1;
  const bucket = bucketNames(report.buckets);
  return (
    <div className="max-h-96 overflow-auto" tabIndex={0}>
      <table className="w-full text-sm">
        <thead className="sticky top-0 bg-surface">
          <tr className="table-head">
            <th className="py-2 pr-4 font-medium">Series</th>
            <th className="px-3 py-2 text-right font-medium">Total</th>
            {bucket.short.map((b, i) => <th key={report.buckets[i]} className="whitespace-nowrap px-3 py-2 text-right font-medium">{b}</th>)}
          </tr>
        </thead>
        <tbody>
          {report.series.map((s) => (
            <tr key={`${seriesKey(s)}|${s.compare ?? ''}`} className="border-b border-border last:border-0">
              <td className="whitespace-nowrap py-2 pr-4">
                {seriesTitle(s, many)}
                {s.compare && <span className="text-muted">, period before</span>}
              </td>
              <td className="px-3 py-2 text-right font-medium tabular-nums">{formatNumber(s.total)}</td>
              {report.buckets.map((b) => <td key={b} className="px-3 py-2 text-right tabular-nums text-muted">{formatNumber(s.points[b] ?? 0)}</td>)}
            </tr>
          ))}
        </tbody>
      </table>
    </div>
  );
}

// --- Funnel ---

export function FunnelView({ report, unit = 'people' }: { report: FunnelBreakdownReport; unit?: string }) {
  const steps = report.overall?.steps ?? [];
  if (!steps.length || steps[0].users_count === 0) return <Nothing>Nobody did the first step in this period.</Nothing>;
  const first = steps[0].users_count;
  return (
    <div>
      <p className="mb-5 text-sm text-muted">
        <strong className="mr-1.5 text-2xl font-semibold tabular-nums tracking-tight text-foreground">{report.overall.overall_conversion}%</strong>
        of {unit} got from the first step to the last
      </p>
      <ol>
        {steps.map((s, i) => (
          <li key={s.step_index}>
            {i > 0 && (
              <div className="ml-[11px] flex min-h-9 flex-wrap items-center gap-x-4 border-l border-border-strong py-2 pl-[23px] text-xs text-muted">
                <span>
                  <span className="tabular-nums">{formatNumber(steps[i - 1].users_count - s.users_count)}</span> stopped here ({s.drop_off_rate}%)
                </span>
                {s.users_count > 0 && <span>{formatDuration(s.median_time_seconds)} median time to continue</span>}
              </div>
            )}
            <div className="flex gap-3">
              <span className="flex h-6 w-6 shrink-0 items-center justify-center rounded-full bg-secondary text-xs font-medium tabular-nums">{i + 1}</span>
              <div className="min-w-0 flex-1">
                <div className="flex items-baseline justify-between gap-3 text-sm">
                  <span className="truncate font-medium" title={s.event_name}>{eventLabel(s.event_name)}</span>
                  <span className="shrink-0 tabular-nums">
                    <strong>{formatNumber(s.users_count)}</strong>
                    <span className="ml-2 inline-block w-12 text-right text-muted">{s.conversion_rate}%</span>
                  </span>
                </div>
                <div className="mt-1.5 h-3 rounded bg-secondary">
                  <div className="h-3 rounded bg-[var(--series-1)]" style={{ width: `${(s.users_count / first) * 100}%` }} />
                </div>
              </div>
            </div>
          </li>
        ))}
      </ol>
    </div>
  );
}

export function FunnelBreakdown({ report, breakdown }: { report: FunnelBreakdownReport; breakdown: string }) {
  const rows = Object.entries(report.breakdowns ?? {}).sort((a, b) => size(b[1]) - size(a[1]));
  if (rows.length === 0) return null;
  return (
    <div className="overflow-x-auto" tabIndex={0}>
      <table className="w-full text-sm">
        <thead>
          <tr className="table-head">
            <th className="py-2 pr-4 font-medium">{breakdownLabel(breakdown)}</th>
            {report.overall.steps.map((s) => (
              <th key={s.step_index} className="max-w-44 truncate px-3 py-2 text-right font-medium" title={s.event_name}>
                {s.step_index + 1}. {eventLabel(s.event_name)}
              </th>
            ))}
            <th className="py-2 pl-3 text-right font-medium">Finished</th>
          </tr>
        </thead>
        <tbody>
          {rows.map(([value, r]) => (
            <tr key={value} className="border-b border-border last:border-0">
              <td className="max-w-56 truncate py-2 pr-4" title={value}>{value}</td>
              {r.steps.map((s, i) => (
                <td key={s.step_index} className="whitespace-nowrap px-3 py-2 text-right tabular-nums">
                  {formatNumber(s.users_count)}
                  {i > 0 && <span className="ml-2 inline-block w-11 text-xs text-muted">{s.conversion_rate}%</span>}
                </td>
              ))}
              <td className="py-2 pl-3 text-right font-semibold tabular-nums">{r.overall_conversion}%</td>
            </tr>
          ))}
        </tbody>
      </table>
    </div>
  );
}

const size = (r: FunnelReport) => r.steps[0]?.users_count ?? 0;

// --- Retention ---

export function RetentionView({ report, granularity = 'week', unit = 'People' }: { report: RetentionReport; granularity?: string; unit?: string }) {
  const cohorts = report.cohorts ?? [];
  const cols = Math.max(0, ...cohorts.map((c) => c.retention.length));
  if (cols === 0) return <Nothing>Nobody started in this period.</Nothing>;
  const name = granularity === 'day' ? 'Day' : granularity === 'month' ? 'Month' : 'Week';

  // The last cell of a row is the period we are in, so the average leaves it out.
  const average = Array.from({ length: cols }, (_, p) => {
    const done = cohorts.filter((c) => c.retention.length - 1 > p);
    const people = done.reduce((n, c) => n + c.cohort_size, 0);
    return people ? (done.reduce((n, c) => n + c.counts[p], 0) / people) * 100 : null;
  });
  // Everybody is there in the first period. The shade compares the ones after.
  const top = Math.max(1, ...cohorts.flatMap((c) => c.retention.slice(1)));
  const shade = (pct: number, p: number) =>
    p === 0 ? undefined : { background: `color-mix(in srgb, var(--series-1) ${Math.round((pct / top) * 48)}%, transparent)` };

  return (
    <div>
      <div className="overflow-x-auto" tabIndex={0}>
        <table className="w-full border-separate border-spacing-0.5 text-sm">
          <thead>
            <tr className="text-xs text-muted">
              <th className="whitespace-nowrap py-1.5 pr-3 text-left font-medium">{name === 'Day' ? 'Started' : `${name} started`}</th>
              <th className="px-2 py-1.5 text-right font-medium">{unit}</th>
              {Array.from({ length: cols }, (_, p) => (
                <th key={p} className="min-w-[42px] whitespace-nowrap px-1 py-1.5 text-center font-medium">{p === 0 ? name : `+${p}`}</th>
              ))}
            </tr>
          </thead>
          <tbody>
            {cohorts.length > 1 && (
              <tr className="font-semibold">
                <td className="py-1 pr-3">Average</td>
                <td />
                {average.map((pct, p) => (
                  <td key={p} className="rounded px-1 py-1.5 text-center tabular-nums" style={pct === null ? undefined : shade(pct, p)}>
                    {pct === null ? '' : `${Math.round(pct)}%`}
                  </td>
                ))}
              </tr>
            )}
            {cohorts.map((c) => (
              <tr key={c.cohort_week}>
                <td className="whitespace-nowrap py-1 pr-3">{formatBucket(granularity === 'month' ? c.cohort_week.slice(0, 7) : c.cohort_week)}</td>
                <td className="px-2 text-right tabular-nums text-muted">{formatNumber(c.cohort_size)}</td>
                {c.retention.map((pct, p) => {
                  const now = p === c.retention.length - 1;
                  return (
                    <td
                      key={p}
                      title={`${formatNumber(c.counts[p])} of ${formatNumber(c.cohort_size)} (${pct}%)${now ? ', so far' : ''}`}
                      className={cn('rounded px-1 py-1.5 text-center tabular-nums', p === 0 && 'text-muted', now && 'italic')}
                      style={shade(pct, p)}
                    >
                      {Math.round(pct)}%{now && p > 0 && '*'}
                    </td>
                  );
                })}
              </tr>
            ))}
          </tbody>
        </table>
      </div>
      <p className="mt-2 text-xs text-muted">* So far. This {name.toLowerCase()} is still going, so the number can grow.</p>
    </div>
  );
}

// --- Paths ---

type PathLink = { step: number; source: string; target: string; count: number };
const PLACE = ['First', 'Second', 'Third', 'Fourth', 'Fifth', 'Sixth', 'Seventh'];

/** One column per place in the visit. Choosing a row shows where it led. */
export function PathsView({ links, mode }: { links: PathLink[]; mode: 'pages' | 'events' }) {
  const [chosen, setChosen] = useState<string[]>([]);
  if (links.length === 0) return <Nothing>No visit had more than one {mode === 'pages' ? 'page' : 'event'} in this period.</Nothing>;

  const sum = (list: PathLink[], by: 'source' | 'target') => {
    const totals = new Map<string, number>();
    for (const l of list) totals.set(l[by], (totals.get(l[by]) ?? 0) + l.count);
    return [...totals].map(([key, value]) => ({ key, value })).sort((a, b) => b.value - a.value);
  };

  const columns: { items: { key: string; value: number }[]; selected?: string }[] = [];
  let items = sum(links.filter((l) => l.step === 1), 'source');
  for (let step = 1; items.length > 0; step++) {
    const next = (key: string) => links.filter((l) => l.step === step && l.source === key);
    const open = items.filter((it) => next(it.key).length > 0);
    const selected = (open.find((it) => it.key === chosen[step - 1]) ?? open[0])?.key;
    columns.push({ items, selected });
    items = selected ? sum(next(selected), 'target') : [];
  }

  return (
    <div>
      <div className="flex gap-4 overflow-x-auto pb-2">
        {columns.map((c, i) => (
          <div key={i} className="min-w-[170px] flex-1">
            <h3 className="mb-2 truncate px-1 text-xs font-medium text-muted" title={columns[i - 1]?.selected}>
              {i === 0 ? `First ${mode === 'pages' ? 'page' : 'event'}` : `${PLACE[i]}, after ${eventLabel(columns[i - 1].selected ?? '')}`}
            </h3>
            <BarList
              items={c.items.slice(0, 10).map((it) => ({ ...it, label: eventLabel(it.key), title: it.key }))}
              selected={c.selected}
              selectHint="Show what came after"
              onSelect={(key) => setChosen([...columns.slice(0, i).map((x) => x.selected ?? ''), key])}
            />
          </div>
        ))}
      </div>
      <p className="mt-2 text-xs text-muted">Counts are visits, for the 40 most common steps. Choose a row to see where it led.</p>
    </div>
  );
}

// --- Stickiness ---

type StickinessBucket = { days: number; users: number; pct?: number };

export function StickinessView({ buckets, height = 260 }: { buckets: StickinessBucket[]; height?: number }) {
  const total = buckets.reduce((n, b) => n + b.users, 0);
  if (total === 0) return <Nothing>No activity in this period.</Nothing>;
  const again = Math.round((1 - (buckets.find((b) => b.days === 1)?.users ?? 0) / total) * 100);
  // Up to the last day anybody reached, and never less than a week.
  const shown = buckets.slice(0, Math.max(7, ...buckets.map((b, i) => (b.users > 0 ? i + 1 : 0))));
  return (
    <div>
      <p className="mb-4 text-sm text-muted">
        <strong className="mr-1.5 text-2xl font-semibold tabular-nums tracking-tight text-foreground">{again}%</strong>
        of {plural(total, 'person', 'people')} were active on more than one day
      </p>
      <TimeChart
        kind="bar"
        label="People by number of active days"
        labels={shown.map((b) => String(b.days))}
        tooltipLabels={shown.map((b) => `Active on ${plural(b.days, 'day')}`)}
        series={[{ key: 'people', name: 'People', values: shown.map((b) => b.users) }]}
        height={height}
      />
      <p className="mt-1 text-center text-xs text-subtle">Days active in the period</p>
    </div>
  );
}

// --- SQL ---

export function SQLTableView({ result, className }: { result: SQLResult; className?: string }) {
  if (result.rows.length === 0) return <Nothing>The query returned no rows.</Nothing>;
  const numeric = result.columns.map((_, i) => result.rows.every((r) => r[i] === null || typeof r[i] === 'number'));
  return (
    <div className={cn('max-h-80 overflow-auto', className)} tabIndex={0}>
      <table className="w-full text-sm">
        <thead className="sticky top-0 bg-surface">
          <tr className="table-head">
            {result.columns.map((c, i) => <th key={i} className={cn('whitespace-nowrap px-3 py-2 font-medium first:pl-0', numeric[i] && 'text-right')}>{c}</th>)}
          </tr>
        </thead>
        <tbody>
          {result.rows.map((row, r) => (
            <tr key={r} className="border-b border-border last:border-0">
              {row.map((v, i) => {
                const text = v === null ? 'null' : typeof v === 'object' ? JSON.stringify(v) : String(v);
                return (
                  <td key={i} title={text.length > 40 ? text : undefined} className={cn('max-w-96 truncate px-3 py-1.5 first:pl-0', numeric[i] && 'text-right tabular-nums', v === null && 'text-subtle')}>
                    {text}
                  </td>
                );
              })}
            </tr>
          ))}
        </tbody>
      </table>
    </div>
  );
}

/** Draws any saved insight's result, in the space of a dashboard tile. */
export function InsightView({ kind, result, config = {}, height = 220 }: { kind: InsightKind; result: unknown; config?: Record<string, unknown>; height?: number }) {
  switch (kind) {
    case 'trends':
      return <TrendView report={result as TrendsReport} display={config.display as ChartDisplay | undefined} height={height} />;
    case 'funnel':
      return <FunnelView report={result as FunnelBreakdownReport} unit={config.group_type ? `${config.group_type}s` : undefined} />;
    case 'retention':
      return <RetentionView report={result as RetentionReport} granularity={config.granularity as string | undefined} />;
    case 'paths': {
      const links = (result as { links?: PathLink[] }).links ?? [];
      if (links.length === 0) return <Nothing>No paths in this period.</Nothing>;
      return (
        <BarList
          items={links
            .filter((l) => l.step === 1)
            .slice(0, 8)
            .map((l) => ({ key: `${l.source} → ${l.target}`, label: `${eventLabel(l.source)} → ${eventLabel(l.target)}`, title: `${l.source} → ${l.target}`, value: l.count }))}
        />
      );
    }
    case 'stickiness':
      return <StickinessView buckets={(result as { buckets?: StickinessBucket[] }).buckets ?? []} height={height} />;
    case 'sql':
      return <SQLTableView result={result as SQLResult} />;
  }
}
