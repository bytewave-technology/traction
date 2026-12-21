import { useState } from 'react';
import {
  Bar,
  BarChart,
  CartesianGrid,
  Line,
  LineChart,
  ResponsiveContainer,
  Tooltip,
  XAxis,
  YAxis,
} from 'recharts';
import type {
  ChartDisplay,
  FunnelBreakdownReport,
  InsightKind,
  RetentionReport,
  SQLResult,
  TrendSeriesResult,
  TrendsReport,
} from '@/lib/api';

/** The chart palette has eight slots; more lines go to the table. */
const MAX_LINES = 8;

const seriesColor = (i: number) => `var(--series-${i + 1})`;

const tooltipStyle = {
  backgroundColor: 'rgba(25, 25, 25, 0.88)',
  border: '1px solid rgba(255,255,255,0.12)',
  borderRadius: '10px',
  fontSize: '12px',
  color: '#ededed',
};

const axisTick = { fontSize: 11, fill: 'rgb(var(--fg-subtle-rgb))' };

const fmt = (v: number) =>
  Math.abs(v) >= 1000 ? v.toLocaleString(undefined, { maximumFractionDigits: 0 }) : v.toLocaleString(undefined, { maximumFractionDigits: 2 });

function seriesTitle(s: TrendSeriesResult) {
  const base = s.is_formula ? s.name : `${s.label} · ${s.name}`;
  return s.breakdown_value ? `${base} · ${s.breakdown_value}` : base;
}

function seriesKey(s: TrendSeriesResult) {
  return `${s.label}|${s.breakdown_value ?? ''}`;
}

/** Bucket labels are UTC dates; the axis shows them short. */
function shortBucket(b: string) {
  if (b.length === 16) return b.slice(5); // 2026-12-21 14:00 -> 12-21 14:00
  return b.slice(5); // 2026-12-21 -> 12-21
}

export function TrendView({ report, display = 'line', height = 260 }: { report: TrendsReport; display?: ChartDisplay; height?: number }) {
  const [showTable, setShowTable] = useState(display === 'table');

  const current = report.series.filter((s) => !s.compare);
  const previous = new Map(report.series.filter((s) => s.compare).map((s) => [seriesKey(s), s]));
  const shown = current.slice(0, MAX_LINES);
  const hidden = current.length - shown.length;

  const rows = report.buckets.map((b) => {
    const row: Record<string, string | number> = { bucket: b };
    shown.forEach((s, i) => {
      row[`s${i}`] = s.points[b] ?? 0;
      const prev = previous.get(seriesKey(s));
      if (prev) row[`p${i}`] = prev.points[b] ?? 0;
    });
    return row;
  });

  if (current.length === 0) {
    return <p className="py-10 text-center text-xs text-muted">No events in this period.</p>;
  }

  if (display === 'number') {
    // A formula is what the series were added for.
    const s = current.find((c) => c.is_formula) ?? current[0];
    const prev = previous.get(seriesKey(s));
    const change = prev && prev.total > 0 ? ((s.total - prev.total) / prev.total) * 100 : null;
    return (
      <div className="flex h-full min-h-[120px] flex-col justify-center gap-1 px-1">
        <div className="text-4xl font-normal tabular-nums tracking-tight text-foreground">{fmt(s.total)}</div>
        <div className="text-xs text-muted">{seriesTitle(s)}</div>
        {change !== null && (
          <div className="text-xs tabular-nums text-muted">
            {change >= 0 ? '▲' : '▼'} {Math.abs(change).toFixed(1)}% vs previous period ({fmt(prev!.total)})
          </div>
        )}
      </div>
    );
  }

  return (
    <div className="space-y-2">
      <div className="flex flex-wrap items-center gap-x-4 gap-y-1">
        {shown.map((s, i) => (
          <span key={seriesKey(s)} className="flex items-center gap-1.5 text-[11px] text-muted">
            <span className="inline-block h-2 w-2 rounded-full" style={{ background: seriesColor(i) }} />
            <span className="text-foreground">{seriesTitle(s)}</span>
            <span className="tabular-nums">{fmt(s.total)}</span>
          </span>
        ))}
        {previous.size > 0 && (
          <span className="flex items-center gap-1.5 text-[11px] text-muted">
            <span className="inline-block w-4 border-t-2 border-dashed border-current" /> previous period
          </span>
        )}
        <button type="button" onClick={() => setShowTable((v) => !v)} className="ml-auto text-[11px] text-muted underline-offset-2 hover:underline">
          {showTable ? 'Chart' : 'Table'}
        </button>
      </div>

      {showTable ? (
        <TrendTable report={report} />
      ) : (
        <div style={{ height }}>
          <ResponsiveContainer width="100%" height="100%">
            {display === 'bar' ? (
              <BarChart data={rows} barGap={2}>
                <CartesianGrid strokeDasharray="2 4" stroke="var(--border)" vertical={false} />
                <XAxis dataKey="bucket" tickFormatter={shortBucket} tick={axisTick} axisLine={false} tickLine={false} />
                <YAxis tick={axisTick} axisLine={false} tickLine={false} width={44} />
                <Tooltip contentStyle={tooltipStyle} cursor={{ fill: 'var(--border)' }} />
                {shown.map((s, i) => (
                  <Bar key={seriesKey(s)} dataKey={`s${i}`} name={seriesTitle(s)} fill={seriesColor(i)} radius={[4, 4, 0, 0]} />
                ))}
              </BarChart>
            ) : (
              <LineChart data={rows}>
                <CartesianGrid strokeDasharray="2 4" stroke="var(--border)" vertical={false} />
                <XAxis dataKey="bucket" tickFormatter={shortBucket} tick={axisTick} axisLine={false} tickLine={false} />
                <YAxis tick={axisTick} axisLine={false} tickLine={false} width={44} />
                <Tooltip
                  contentStyle={tooltipStyle}
                  cursor={{ stroke: 'var(--border-strong)', strokeWidth: 1, strokeDasharray: '3 3' }}
                />
                {shown.map((s, i) => (
                  <Line
                    key={seriesKey(s)}
                    type="monotone"
                    dataKey={`s${i}`}
                    name={seriesTitle(s)}
                    stroke={seriesColor(i)}
                    strokeWidth={2}
                    dot={false}
                    activeDot={{ r: 4, stroke: 'var(--surface)', strokeWidth: 2 }}
                  />
                ))}
                {shown.map((s, i) =>
                  previous.has(seriesKey(s)) ? (
                    <Line
                      key={`prev-${seriesKey(s)}`}
                      type="monotone"
                      dataKey={`p${i}`}
                      name={`${seriesTitle(s)} (previous)`}
                      stroke={seriesColor(i)}
                      strokeOpacity={0.5}
                      strokeDasharray="4 4"
                      strokeWidth={2}
                      dot={false}
                    />
                  ) : null
                )}
              </LineChart>
            )}
          </ResponsiveContainer>
        </div>
      )}
      {hidden > 0 && !showTable && <p className="text-[11px] text-muted">{hidden} more in the table.</p>}
    </div>
  );
}

function TrendTable({ report }: { report: TrendsReport }) {
  return (
    <div className="max-h-80 overflow-auto">
      <table className="w-full text-left text-[11px]">
        <thead className="sticky top-0 bg-surface text-subtle">
          <tr>
            <th className="px-2 py-1 font-normal">Series</th>
            <th className="px-2 py-1 text-right font-normal">Total</th>
            {report.buckets.map((b) => (
              <th key={b} className="whitespace-nowrap px-2 py-1 text-right font-normal">{shortBucket(b)}</th>
            ))}
          </tr>
        </thead>
        <tbody>
          {report.series.map((s) => (
            <tr key={`${seriesKey(s)}|${s.compare ?? ''}`} className="border-t border-border/60">
              <td className="whitespace-nowrap px-2 py-1 text-foreground">
                {seriesTitle(s)}
                {s.compare && <span className="text-muted"> (previous)</span>}
              </td>
              <td className="px-2 py-1 text-right tabular-nums text-foreground">{fmt(s.total)}</td>
              {report.buckets.map((b) => (
                <td key={b} className="px-2 py-1 text-right tabular-nums text-muted">{fmt(s.points[b] ?? 0)}</td>
              ))}
            </tr>
          ))}
        </tbody>
      </table>
    </div>
  );
}

export function FunnelView({ report }: { report: FunnelBreakdownReport }) {
  const steps = report.overall?.steps ?? [];
  if (steps.length === 0 || steps[0].users_count === 0) {
    return <p className="py-10 text-center text-xs text-muted">Nobody entered this funnel in the period.</p>;
  }
  const max = steps[0].users_count;
  return (
    <div className="space-y-2">
      {steps.map((s) => (
        <div key={s.step_index} className="space-y-1">
          <div className="flex items-baseline justify-between text-[11px]">
            <span className="text-foreground">
              {s.step_index + 1}. {s.event_name}
            </span>
            <span className="tabular-nums text-muted">
              {fmt(s.users_count)} · {s.conversion_rate}%
            </span>
          </div>
          <div className="h-2 rounded-full bg-surface-elevated">
            <div className="h-2 rounded-full" style={{ width: `${(s.users_count / max) * 100}%`, background: seriesColor(0) }} />
          </div>
        </div>
      ))}
      <p className="pt-1 text-[11px] text-muted">Overall conversion {report.overall.overall_conversion}%</p>
    </div>
  );
}

export function RetentionView({ report }: { report: RetentionReport }) {
  if (!report.cohorts?.length) return <p className="py-10 text-center text-xs text-muted">No cohorts in this period.</p>;
  const cols = Math.max(...report.cohorts.map((c) => c.retention.length));
  return (
    <div className="overflow-auto">
      <table className="w-full text-[11px]">
        <thead className="text-subtle">
          <tr>
            <th className="px-2 py-1 text-left font-normal">Cohort</th>
            <th className="px-2 py-1 text-right font-normal">Size</th>
            {Array.from({ length: cols }, (_, i) => (
              <th key={i} className="px-2 py-1 text-right font-normal">{i}</th>
            ))}
          </tr>
        </thead>
        <tbody>
          {report.cohorts.map((c) => (
            <tr key={c.cohort_week}>
              <td className="px-2 py-1 text-foreground">{c.cohort_week}</td>
              <td className="px-2 py-1 text-right tabular-nums text-muted">{c.cohort_size}</td>
              {Array.from({ length: cols }, (_, i) => {
                const pct = c.retention[i];
                return (
                  <td
                    key={i}
                    className="px-2 py-1 text-right tabular-nums text-foreground"
                    style={{ background: pct === undefined ? undefined : `color-mix(in srgb, var(--series-1) ${Math.round(pct * 0.8)}%, transparent)` }}
                  >
                    {pct === undefined ? '' : `${pct}%`}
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

export function SQLTableView({ result }: { result: SQLResult }) {
  return (
    <div className="max-h-80 overflow-auto">
      <table className="w-full text-left font-mono text-[11px]">
        <thead className="sticky top-0 border-b border-border bg-surface text-subtle">
          <tr>{result.columns.map((c) => <th key={c} className="px-2 py-1 font-normal">{c}</th>)}</tr>
        </thead>
        <tbody>
          {result.rows.map((row, ri) => (
            <tr key={ri} className="border-b border-border/50">
              {row.map((cell, ci) => <td key={ci} className="px-2 py-1 text-foreground">{String(cell ?? 'null')}</td>)}
            </tr>
          ))}
        </tbody>
      </table>
    </div>
  );
}

type PathsResult = { links?: { step: number; source: string; target: string; count: number }[] };
type StickinessResult = { buckets?: { days: number; users: number }[] };

/** Draws any saved insight's result. */
export function InsightView({
  kind,
  result,
  display,
  height,
}: {
  kind: InsightKind;
  result: unknown;
  display?: ChartDisplay;
  height?: number;
}) {
  switch (kind) {
    case 'trends':
      return <TrendView report={result as TrendsReport} display={display} height={height} />;
    case 'funnel':
      return <FunnelView report={result as FunnelBreakdownReport} />;
    case 'retention':
      return <RetentionView report={result as RetentionReport} />;
    case 'sql':
      return <SQLTableView result={result as SQLResult} />;
    case 'paths': {
      const links = (result as PathsResult).links ?? [];
      return (
        <div className="space-y-1">
          {links.slice(0, 12).map((l, i) => (
            <div key={i} className="flex justify-between font-mono text-[11px]">
              <span className="truncate text-foreground">
                {l.source} → {l.target}
              </span>
              <span className="tabular-nums text-muted">{l.count}</span>
            </div>
          ))}
        </div>
      );
    }
    case 'stickiness': {
      const buckets = (result as StickinessResult).buckets ?? [];
      return (
        <div style={{ height: height ?? 220 }}>
          <ResponsiveContainer width="100%" height="100%">
            <BarChart data={buckets}>
              <CartesianGrid strokeDasharray="2 4" stroke="var(--border)" vertical={false} />
              <XAxis dataKey="days" tick={axisTick} axisLine={false} tickLine={false} />
              <YAxis tick={axisTick} axisLine={false} tickLine={false} width={44} />
              <Tooltip contentStyle={tooltipStyle} cursor={{ fill: 'var(--border)' }} />
              <Bar dataKey="users" fill={seriesColor(0)} radius={[4, 4, 0, 0]} />
            </BarChart>
          </ResponsiveContainer>
        </div>
      );
    }
  }
}
