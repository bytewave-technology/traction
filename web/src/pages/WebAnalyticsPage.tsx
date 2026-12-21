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
import { ArrowDownRight, ArrowUpRight, RefreshCw } from 'lucide-react';
import { api, type BreakdownItem, type WebAnalyticsReport } from '@/lib/api';
import { useApp } from '@/context/AppContext';
import { formatChartLabel, formatDuration, formatNumber } from '@/lib/utils';
import { Button } from '@/components/ui/button';
import { Card } from '@/components/ui/badge';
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
    <div className="space-y-6">
      <div className="flex flex-wrap items-center justify-between gap-3">
        <div>
          <h1 className="text-base font-semibold tracking-tight text-foreground">Web Analytics</h1>
          <p className="text-xs text-muted">
            Cookieless traffic overview for <span className="font-mono text-foreground">{currentProject.name}</span>.
          </p>
        </div>
        <Button variant="secondary" size="sm" onClick={load} disabled={loading}>
          <RefreshCw className={`h-3.5 w-3.5 ${loading ? 'animate-spin' : ''}`} />
          Refresh
        </Button>
      </div>

      {/* Onboarding Quick Setup when project has zero events */}
      {!loading && kpis && kpis.total_events === 0 && (
        <Card className="p-5 border-primary/30 bg-surface-elevated/60">
          <h2 className="text-xs font-semibold text-foreground">No events ingested yet</h2>
          <p className="mt-1 mb-3 text-xs text-muted">
            Install the embedded SDK in your application or send a test event to verify your pipeline.
          </p>
          <InstallSnippet
            projectId={currentProject.id}
            publicKey={currentProject.public_write_key}
            onTestSent={load}
          />
        </Card>
      )}

      {/* KPI Row */}
      <div className="grid gap-3 sm:grid-cols-2 lg:grid-cols-4">
        <KPICard
          label="Unique Visitors"
          value={kpis ? formatNumber(kpis.unique_visitors) : '—'}
          delta={kpis?.visitors_delta_pct}
        />
        <KPICard
          label="Pageviews"
          value={kpis ? formatNumber(kpis.pageviews) : '—'}
          delta={kpis?.pageviews_delta_pct}
        />
        <KPICard
          label="Bounce Rate"
          value={kpis ? `${kpis.bounce_rate.toFixed(1)}%` : '—'}
          delta={kpis?.bounce_rate_delta_pct}
          invertDelta
          deltaSuffix="pp"
        />
        <KPICard
          label="Avg Session"
          value={kpis ? formatDuration(kpis.avg_session_seconds) : '—'}
        />
      </div>

      {/* Timeseries Chart */}
      <Card className="p-5">
        <div className="mb-4 flex flex-wrap items-center justify-between gap-2">
          <div>
            <h2 className="text-xs font-semibold text-foreground">Traffic Over Time</h2>
            <p className="text-[11px] text-muted">
              {range === '24h' ? 'Hourly granularity' : 'Daily granularity'} • UTC
            </p>
          </div>
          <div className="flex items-center rounded-md border border-border bg-background p-0.5">
            {(['visitors', 'pageviews', 'events'] as const).map((m) => (
              <button
                key={m}
                type="button"
                onClick={() => setMetric(m)}
                className={`rounded px-2.5 py-1 text-[11px] font-medium capitalize transition-colors ${
                  metric === m
                    ? 'bg-surface-elevated text-foreground border border-border'
                    : 'text-muted hover:text-foreground border border-transparent'
                }`}
              >
                {m}
              </button>
            ))}
          </div>
        </div>

        <div className="h-64 w-full">
          <ResponsiveContainer width="100%" height="100%">
            <AreaChart data={chartData} margin={{ top: 6, right: 8, left: -16, bottom: 0 }}>
              <defs>
                <linearGradient id="tractionArea" x1="0" y1="0" x2="0" y2="1">
                  <stop offset="5%" stopColor="#4A7BFF" stopOpacity={0.28} />
                  <stop offset="95%" stopColor="#4A7BFF" stopOpacity={0} />
                </linearGradient>
              </defs>
              <CartesianGrid strokeDasharray="3 3" stroke="rgba(148,163,184,0.12)" vertical={false} />
              <XAxis
                dataKey="label"
                tick={{ fontSize: 11, fill: '#9398A2' }}
                axisLine={false}
                tickLine={false}
                minTickGap={24}
              />
              <YAxis
                tick={{ fontSize: 11, fill: '#9398A2' }}
                axisLine={false}
                tickLine={false}
                allowDecimals={false}
              />
              <Tooltip
                contentStyle={{
                  backgroundColor: '#0F1012',
                  border: '1px solid rgba(255,255,255,0.12)',
                  borderRadius: '8px',
                  fontSize: '12px',
                  color: '#F2F3F5',
                }}
              />
              <Area
                type="monotone"
                dataKey={metric}
                stroke="#4A7BFF"
                strokeWidth={1.75}
                fill="url(#tractionArea)"
                activeDot={{ r: 4, fill: '#4A7BFF', stroke: '#08090A', strokeWidth: 2 }}
              />
            </AreaChart>
          </ResponsiveContainer>
        </div>
      </Card>

      {/* Breakdowns Grid */}
      <div className="grid gap-4 lg:grid-cols-2">
        <BreakdownCard title="Top Pages" items={report?.top_pages || []} mono />
        <BreakdownCard title="Top Referrers" items={report?.referrers || []} />
        <BreakdownCard title="UTM Sources" items={report?.utm_sources || []} mono />
        <div className="grid gap-4 sm:grid-cols-2">
          <BreakdownCard title="Devices" items={report?.devices || []} />
          <BreakdownCard title="Browsers" items={report?.browsers || []} />
        </div>
      </div>
    </div>
  );
}

function KPICard({
  label,
  value,
  delta,
  invertDelta,
  deltaSuffix = '%',
}: {
  label: string;
  value: string;
  delta?: number;
  invertDelta?: boolean;
  deltaSuffix?: string;
}) {
  const hasDelta = typeof delta === 'number' && !Number.isNaN(delta);
  const isGood = hasDelta ? (invertDelta ? delta <= 0 : delta >= 0) : true;

  return (
    <Card className="p-4">
      <div className="text-[11px] font-medium text-muted">{label}</div>
      <div className="mt-2 flex items-baseline justify-between gap-2">
        <div className="font-mono text-2xl font-semibold tracking-tight text-foreground tabular-nums">
          {value}
        </div>
        {hasDelta && (
          <span
            className={`inline-flex items-center gap-0.5 font-mono text-[11px] tabular-nums ${
              delta === 0 ? 'text-muted' : isGood ? 'text-positive' : 'text-negative'
            }`}
          >
            {delta > 0 ? (
              <ArrowUpRight className="h-3 w-3" />
            ) : delta < 0 ? (
              <ArrowDownRight className="h-3 w-3" />
            ) : null}
            {delta > 0 ? `+${delta.toFixed(1)}` : delta.toFixed(1)}
            {deltaSuffix}
          </span>
        )}
      </div>
    </Card>
  );
}

function BreakdownCard({
  title,
  items,
  mono,
}: {
  title: string;
  items: BreakdownItem[];
  mono?: boolean;
}) {
  const max = items.reduce((m, it) => Math.max(m, it.count), 1);

  return (
    <Card className="p-4">
      <div className="mb-3 flex items-center justify-between">
        <h3 className="text-xs font-semibold text-foreground">{title}</h3>
        <span className="font-mono text-[10px] uppercase text-subtle">Count</span>
      </div>
      {items.length === 0 ? (
        <div className="py-8 text-center text-xs text-subtle">No data for this period</div>
      ) : (
        <div className="space-y-1.5">
          {items.map((it) => (
            <div key={it.name} className="relative overflow-hidden rounded px-2 py-1.5">
              <div
                className="pointer-events-none absolute inset-y-0 left-0 rounded bg-primary/10"
                style={{ width: `${Math.max(4, (it.count / max) * 100)}%` }}
              />
              <div className="relative flex items-center justify-between gap-3 text-xs">
                <span className={`truncate text-foreground ${mono ? 'font-mono text-[11px]' : ''}`}>
                  {it.name}
                </span>
                <span className="shrink-0 font-mono text-[11px] text-muted tabular-nums">
                  {formatNumber(it.count)}{' '}
                  <span className="text-subtle">({it.percentage.toFixed(0)}%)</span>
                </span>
              </div>
            </div>
          ))}
        </div>
      )}
    </Card>
  );
}
