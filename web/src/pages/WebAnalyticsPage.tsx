import { useCallback, useEffect, useState } from 'react';
import {
  Area,
  AreaChart,
  CartesianGrid,
  ResponsiveContainer,
  Tooltip,
  XAxis,
  YAxis,
} from 'recharts';
import { ArrowDownRight, ArrowUpRight, Info, RefreshCw } from 'lucide-react';
import { api, type BreakdownItem, type WebAnalyticsReport } from '@/lib/api';
import { useApp } from '@/context/AppContext';
import { formatChartLabel, formatDuration, formatNumber } from '@/lib/utils';
import { Button } from '@/components/ui/button';
import { Card } from '@/components/ui/badge';
import { SkeletonBar, SkeletonReveal } from '@/components/ui/skeleton-reveal';
import { InstallSnippet } from '@/components/InstallSnippet';

export function WebAnalyticsPage() {
  const { currentProject, range } = useApp();
  const [report, setReport] = useState<WebAnalyticsReport | null>(null);
  const [loading, setLoading] = useState(true);
  const [metric, setMetric] = useState<'visitors' | 'pageviews' | 'events'>('visitors');

  const load = useCallback(async () => {
    if (!currentProject) return;
    setLoading(true);
    try {
      const data = await api.webAnalytics(currentProject.id, range);
      setReport(data);
    } finally {
      setLoading(false);
    }
  }, [currentProject, range]);

  useEffect(() => {
    load();
  }, [load]);

  if (!currentProject) {
    return <div className="text-xs text-muted">Select or create a project to view analytics.</div>;
  }

  const kpis = report?.kpis;
  const chartData = (report?.timeseries || []).map((b) => ({
    ...b,
    label: formatChartLabel(b.timestamp, range),
  }));

  return (
    <div className="space-y-5">
      <div className="flex flex-wrap items-end justify-between gap-3">
        <div>
          <h1 className="text-xl font-normal tracking-tight text-foreground">Overview</h1>
          <p className="mt-0.5 text-xs text-muted">
            Cookieless traffic &amp; engagement for <span className="font-mono text-foreground/85">{currentProject.name}</span>.
          </p>
        </div>
        <Button variant="secondary" size="sm" onClick={load} disabled={loading}>
          <RefreshCw className={`h-3.5 w-3.5 ${loading ? 'animate-spin' : ''}`} />
          Refresh
        </Button>
      </div>

      {/* Onboarding Quick Setup when project has zero events */}
      {!loading && kpis && kpis.total_events === 0 && (
        <Card className="skel-in p-5">
          <h2 className="text-sm font-medium text-foreground">Awaiting your first event</h2>
          <p className="mt-1 mb-4 text-xs text-muted">
            Drop the snippet into your app, copy the prompt for your coding agent, or send a synthetic test event right now.
          </p>
          <InstallSnippet
            projectId={currentProject.id}
            publicKey={currentProject.public_write_key}
            onTestSent={load}
          />
        </Card>
      )}

      {/* Calm KPI Row with fixed-height SkeletonReveal (zero vertical jump) */}
      <div className="grid gap-3 sm:grid-cols-2 lg:grid-cols-4">
        <KPICard
          label="Visitors"
          info="Unique people seen in this range (daily cookieless hash or merged person_id)."
          value={kpis ? formatNumber(kpis.unique_visitors) : null}
          delta={kpis?.visitors_delta_pct}
        />
        <KPICard
          label="Pageviews"
          info="Total page loads and SPA route transitions."
          value={kpis ? formatNumber(kpis.pageviews) : null}
          delta={kpis?.pageviews_delta_pct}
        />
        <KPICard
          label="Bounce rate"
          info="Share of single-pageview sessions with no further interaction."
          value={kpis ? `${kpis.bounce_rate.toFixed(1)}%` : null}
          delta={kpis?.bounce_rate_delta_pct}
          invertDelta
          deltaSuffix="pp"
        />
        <KPICard
          label="Avg. visit"
          info="Average duration between first and last event in a session."
          value={kpis ? formatDuration(kpis.avg_session_seconds) : null}
        />
      </div>

      {/* Timeseries Chart Card */}
      <Card className="p-5">
        <div className="mb-4 flex flex-wrap items-center justify-between gap-2">
          <div>
            <h2 className="text-sm font-medium text-foreground">Traffic</h2>
            <p className="text-[11px] text-subtle">
              {range === '24h' ? 'Hourly granularity' : 'Daily granularity'} · UTC
            </p>
          </div>
          <div className="seg-group">
            {(['visitors', 'pageviews', 'events'] as const).map((m) => (
              <button
                key={m}
                type="button"
                onClick={() => setMetric(m)}
                className={`seg-pill capitalize ${metric === m ? 'seg-pill-active' : 'seg-pill-idle'}`}
              >
                {m}
              </button>
            ))}
          </div>
        </div>

        <SkeletonReveal
          ready={!loading && Boolean(report)}
          skeleton={<div className="h-64 w-full rounded-lg bg-secondary/40" />}
        >
          <div className="h-64 w-full">
            <ResponsiveContainer width="100%" height="100%">
              <AreaChart data={chartData} margin={{ top: 8, right: 8, left: -18, bottom: 0 }}>
                <defs>
                  <linearGradient id="oaArea" x1="0" y1="0" x2="0" y2="1">
                    <stop offset="0%" stopColor="var(--primary)" stopOpacity={0.22} />
                    <stop offset="100%" stopColor="var(--primary)" stopOpacity={0.0} />
                  </linearGradient>
                </defs>
                <CartesianGrid strokeDasharray="2 4" stroke="var(--border)" vertical={false} />
                <XAxis
                  dataKey="label"
                  tick={{ fontSize: 11, fill: 'rgb(var(--fg-subtle-rgb))' }}
                  axisLine={false}
                  tickLine={false}
                  minTickGap={26}
                />
                <YAxis
                  tick={{ fontSize: 11, fill: 'rgb(var(--fg-subtle-rgb))' }}
                  axisLine={false}
                  tickLine={false}
                  allowDecimals={false}
                />
                <Tooltip
                  cursor={{ stroke: 'var(--border-strong)', strokeWidth: 1, strokeDasharray: '3 3' }}
                  contentStyle={{
                    backgroundColor: 'rgba(25, 25, 25, 0.88)',
                    backdropFilter: 'blur(8px)',
                    border: '1px solid rgba(255,255,255,0.12)',
                    borderRadius: '10px',
                    fontSize: '12px',
                    color: '#ededed',
                    boxShadow: '0 8px 24px rgba(0,0,0,0.25)',
                  }}
                />
                <Area
                  type="monotone"
                  dataKey={metric}
                  stroke="var(--primary)"
                  strokeWidth={1.75}
                  fill="url(#oaArea)"
                  activeDot={{ r: 4, fill: 'var(--primary)', stroke: 'var(--surface)', strokeWidth: 2 }}
                />
              </AreaChart>
            </ResponsiveContainer>
          </div>
        </SkeletonReveal>
      </Card>

      {/* Breakdowns Grid */}
      <div className="grid gap-4 lg:grid-cols-2">
        <BreakdownCard title="Pages" items={report?.top_pages || []} loading={loading} mono />
        <BreakdownCard title="Referrers" items={report?.referrers || []} loading={loading} />
        <BreakdownCard title="UTM sources" items={report?.utm_sources || []} loading={loading} mono />
        <BreakdownCard title="Countries" items={report?.countries || []} loading={loading} />
        <div className="grid gap-4 sm:grid-cols-3 lg:col-span-2">
          <BreakdownCard title="Devices" items={report?.devices || []} loading={loading} />
          <BreakdownCard title="Browsers" items={report?.browsers || []} loading={loading} />
          <BreakdownCard title="OS" items={report?.os || []} loading={loading} />
        </div>
      </div>
    </div>
  );
}

function KPICard({
  label,
  info,
  value,
  delta,
  invertDelta,
  deltaSuffix = '%',
}: {
  label: string;
  info: string;
  value: string | null;
  delta?: number;
  invertDelta?: boolean;
  deltaSuffix?: string;
}) {
  const hasDelta = typeof delta === 'number' && !Number.isNaN(delta);
  const isGood = hasDelta ? (invertDelta ? delta <= 0 : delta >= 0) : true;

  return (
    <Card className="p-4">
      <div className="flex items-center justify-between gap-2">
        <span className="text-xs text-muted">{label}</span>
        <span title={info} className="cursor-help text-subtle/70 hover:text-muted">
          <Info className="h-3.5 w-3.5" />
        </span>
      </div>
      <SkeletonReveal
        ready={value !== null}
        skeleton={<SkeletonBar className="mt-2.5 h-8 w-20" />}
      >
        <div className="mt-2 flex items-baseline justify-between gap-2">
          <div className="text-[28px] font-normal leading-none tracking-tight text-foreground tabular-nums">
            {value}
          </div>
          {hasDelta && (
            <span
              className={`inline-flex items-center gap-0.5 font-mono text-[11px] tabular-nums ${
                delta === 0 ? 'text-subtle' : isGood ? 'text-positive' : 'text-negative'
              }`}
            >
              {delta > 0 ? <ArrowUpRight className="h-3 w-3" /> : delta < 0 ? <ArrowDownRight className="h-3 w-3" /> : null}
              {delta > 0 ? `+${delta.toFixed(1)}` : delta.toFixed(1)}
              {deltaSuffix}
            </span>
          )}
        </div>
      </SkeletonReveal>
    </Card>
  );
}

function BreakdownCard({
  title,
  items,
  loading,
  mono,
}: {
  title: string;
  items: BreakdownItem[];
  loading: boolean;
  mono?: boolean;
}) {
  const max = items.reduce((m, it) => Math.max(m, it.count), 1);

  return (
    <Card className="overflow-hidden">
      <div className="flex items-center justify-between px-4 pt-4 pb-2.5">
        <h3 className="text-[13px] font-medium text-foreground">{title}</h3>
        <span className="font-mono text-[10px] uppercase tracking-wide text-subtle">Count</span>
      </div>
      <SkeletonReveal
        ready={!loading}
        className="px-2 pb-3"
        skeleton={
          <div className="space-y-2 px-2 py-1">
            {[72, 58, 46, 34].map((w) => (
              <div key={w} className="flex items-center justify-between gap-4 py-1">
                <SkeletonBar className="h-3" />
                <SkeletonBar className="h-3 w-10 shrink-0" />
              </div>
            ))}
          </div>
        }
      >
        {items.length === 0 ? (
          <div className="px-2 py-8 text-center text-xs text-subtle">No data for this period</div>
        ) : (
          <ul className="space-y-0.5">
            {items.map((it) => (
              <li
                key={it.name}
                className="group relative overflow-hidden rounded-lg px-2.5 py-1.5 transition-colors hover:bg-secondary/50"
              >
                <div
                  className="pointer-events-none absolute inset-y-0 left-0 rounded-lg bg-primary/10 transition-all duration-300"
                  style={{ width: `${Math.max(3, (it.count / max) * 100)}%` }}
                />
                <div className="relative flex items-center justify-between gap-3 text-xs">
                  <span className={`truncate text-foreground/90 ${mono ? 'font-mono text-[11px]' : ''}`}>
                    {it.name}
                  </span>
                  <span className="shrink-0 font-mono text-[11px] text-muted tabular-nums">
                    {formatNumber(it.count)}{' '}
                    <span className="text-subtle">{it.percentage.toFixed(0)}%</span>
                  </span>
                </div>
              </li>
            ))}
          </ul>
        )}
      </SkeletonReveal>
    </Card>
  );
}
