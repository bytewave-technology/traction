import { useState } from 'react';
import { ArrowDown, ArrowUp } from 'lucide-react';
import type { BreakdownItem, WebAnalyticsReport, WebField } from '@/lib/api';
import { countryName, formatBucket, formatDuration, formatNumber } from '@/lib/utils';
import { cn } from '@/lib/utils';
import { BarList } from '@/components/charts/BarList';
import { Legend, TimeChart } from '@/components/charts/TimeChart';
import { Card } from '@/components/ui/badge';

type Metric = 'visitors' | 'pageviews' | 'events';
const METRIC_NAMES: Record<Metric, string> = { visitors: 'Visitors', pageviews: 'Pageviews', events: 'Events' };

export const FIELD_NAMES: Record<WebField, string> = {
  page: 'Page', referrer: 'Referrer', utm_source: 'UTM source', device: 'Device', browser: 'Browser', os: 'System', country: 'Country', event: 'Event',
};

/** The web analytics of a period. It only draws: the landing page shows it too. */
export function WebReport({
  report,
  onFilter,
  height = 260,
  compact = false,
}: {
  report: WebAnalyticsReport;
  onFilter?: (field: WebField, value: string) => void;
  height?: number;
  /** Leaves out the second row of breakdowns. */
  compact?: boolean;
}) {
  const [metric, setMetric] = useState<Metric>('visitors');
  const k = report.kpis;
  const values = report.timeseries.map((b) => b[metric]);
  const previous = report.previous.map((b) => b[metric]);
  const delta = (v: number) => (k.has_previous ? v : undefined);

  return (
    <div className="space-y-4">
      <Card>
        <div className="grid grid-cols-2 border-b border-border sm:grid-cols-3 lg:grid-cols-5">
          <Stat name="Visitors" value={formatNumber(k.unique_visitors)} delta={delta(k.visitors_delta_pct)} active={metric === 'visitors'} onClick={() => setMetric('visitors')} />
          <Stat name="Pageviews" value={formatNumber(k.pageviews)} delta={delta(k.pageviews_delta_pct)} active={metric === 'pageviews'} onClick={() => setMetric('pageviews')} />
          <Stat name="Events" value={formatNumber(k.total_events)} active={metric === 'events'} onClick={() => setMetric('events')} />
          <Stat name="Bounce rate" value={`${k.bounce_rate}%`} delta={delta(k.bounce_rate_delta_pct)} unit=" pts" lessIsBetter hint="Visits with a single event" />
          <Stat name="Visit length" value={formatDuration(k.avg_session_seconds)} delta={delta(k.avg_session_delta_pct)} hint="Average time from the first event of a visit to its last" />
        </div>
        <div className="px-4 pb-3 pt-4 sm:px-5">
          <TimeChart
            label={`${METRIC_NAMES[metric]} over time`}
            labels={report.timeseries.map((b) => formatBucket(b.timestamp))}
            tooltipLabels={report.timeseries.map((b) => formatBucket(b.timestamp, true))}
            series={[
              { key: metric, name: METRIC_NAMES[metric], values },
              ...(k.has_previous ? [{ key: 'previous', name: 'Previous period', values: previous, previous: true }] : []),
            ]}
            height={height}
            partialLast
          />
          {k.has_previous && (
            <div className="mt-2">
              <Legend
                items={[
                  { key: 'now', name: METRIC_NAMES[metric], color: 'var(--series-1)' },
                  { key: 'previous', name: 'Previous period', color: 'var(--fg-subtle)', dashed: true },
                ]}
              />
            </div>
          )}
        </div>
      </Card>

      <div className="grid gap-4 md:grid-cols-2">
        <Breakdown groups={[{ field: 'page', name: 'Pages', items: report.top_pages }]} onFilter={onFilter} />
        <Breakdown
          groups={[
            { field: 'referrer', name: 'Referrers', items: report.referrers },
            { field: 'utm_source', name: 'UTM sources', items: report.utm_sources },
          ]}
          onFilter={onFilter}
        />
      </div>
      {!compact && (
        <div className="grid gap-4 md:grid-cols-2 xl:grid-cols-3">
          <Breakdown groups={[{ field: 'country', name: 'Countries', items: report.countries }]} onFilter={onFilter} />
          <Breakdown
            groups={[
              { field: 'device', name: 'Devices', items: report.devices },
              { field: 'browser', name: 'Browsers', items: report.browsers },
              { field: 'os', name: 'Systems', items: report.os },
            ]}
            onFilter={onFilter}
          />
          <Breakdown groups={[{ field: 'event', name: 'Your events', items: report.top_events }]} onFilter={onFilter} empty="Events you capture yourself show up here." />
        </div>
      )}
    </div>
  );
}

function Stat({
  name, value, delta, unit = '%', lessIsBetter, active, onClick, hint,
}: {
  name: string;
  value: string;
  delta?: number;
  unit?: string;
  lessIsBetter?: boolean;
  active?: boolean;
  onClick?: () => void;
  hint?: string;
}) {
  const good = delta !== undefined && (lessIsBetter ? delta < 0 : delta > 0);
  const body = (
    <>
      <span className={cn('block text-xs', active ? 'font-medium text-accent' : 'text-muted')}>{name}</span>
      <span className="mt-1 block text-2xl font-semibold tabular-nums tracking-tight">{value}</span>
      <span className={cn('mt-0.5 flex items-center gap-0.5 text-xs tabular-nums', delta === undefined || delta === 0 ? 'text-subtle' : good ? 'text-positive' : 'text-negative')}>
        {delta === undefined ? (
          <span aria-hidden="true">&nbsp;</span>
        ) : delta === 0 ? (
          'No change'
        ) : (
          <>
            {delta > 0 ? <ArrowUp className="h-3 w-3" aria-label="up" /> : <ArrowDown className="h-3 w-3" aria-label="down" />}
            {Math.abs(delta)}
            {unit}
          </>
        )}
      </span>
    </>
  );
  const cls = 'relative px-4 py-3.5 text-left sm:px-5';
  if (!onClick) return <div className={cls} title={hint}>{body}</div>;
  return (
    <button
      type="button"
      aria-pressed={active}
      onClick={onClick}
      className={cn(cls, 'transition-colors focus-visible:-outline-offset-2', active ? 'after:absolute after:inset-x-0 after:-bottom-px after:h-0.5 after:bg-accent' : 'hover:bg-surface-elevated')}
    >
      {body}
    </button>
  );
}

function Breakdown({
  groups,
  onFilter,
  empty = 'Nothing in this period.',
}: {
  groups: { field: WebField; name: string; items: BreakdownItem[] }[];
  onFilter?: (field: WebField, value: string) => void;
  empty?: string;
}) {
  const [at, setAt] = useState(0);
  const g = groups[at];
  return (
    <Card className="flex flex-col p-3 sm:p-4">
      <div className="mb-2.5 flex items-center justify-between gap-3 px-1">
        {groups.length === 1 ? (
          <h2 className="text-sm">{g.name}</h2>
        ) : (
          <div className="flex gap-4" role="tablist">
            {groups.map((it, i) => (
              <button
                key={it.field}
                type="button"
                role="tab"
                aria-selected={i === at}
                onClick={() => setAt(i)}
                className={cn('text-sm transition-colors', i === at ? 'font-semibold' : 'text-muted hover:text-foreground')}
              >
                {it.name}
              </button>
            ))}
          </div>
        )}
        <span className="text-xs text-subtle">Visitors</span>
      </div>
      {g.items.length === 0 ? (
        <p className="flex flex-1 items-center justify-center px-4 py-10 text-center text-sm text-muted">{empty}</p>
      ) : (
        <BarList
          items={g.items.map((it) => ({
            key: it.name,
            label: g.field === 'country' ? countryName(it.name) : it.name,
            title: g.field === 'country' ? countryName(it.name) : it.name,
            value: it.visitors,
            note: `${Math.round(it.percentage)}%`,
          }))}
          onSelect={onFilter && ((key) => onFilter(g.field, key))}
        />
      )}
    </Card>
  );
}
