import { useSearchParams } from 'react-router-dom';
import { X } from 'lucide-react';
import { api, type WebField } from '@/lib/api';
import { useProjectQuery } from '@/lib/query';
import { cn, countryName, plural } from '@/lib/utils';
import { useApp } from '@/context/AppContext';
import { RangePicker } from '@/components/RangePicker';
import { TimeZoneButton } from '@/components/TimeZone';
import { FIELD_NAMES, WebReport } from '@/components/WebReport';
import { Setup } from '@/components/Setup';
import { Card } from '@/components/ui/badge';
import { EmptyState, ErrorState, PageHeader } from '@/components/ui/page';

export function OverviewPage() {
  const { range } = useApp();
  const [params, setParams] = useSearchParams();
  const filters = params.getAll('filter').flatMap((f) => {
    const i = f.indexOf(':');
    return i > 0 && f.slice(0, i) in FIELD_NAMES ? [{ field: f.slice(0, i) as WebField, value: f.slice(i + 1) }] : [];
  });

  const names = useProjectQuery(['event-names', '12m'], (pid) => api.listEventNames(pid, '12m'));
  const web = useProjectQuery(['web', range, params.getAll('filter')], (pid) => api.webAnalytics(pid, range, filters), { refetchInterval: 60_000 });

  // One value per field: choosing another page replaces the first.
  const setFilter = (field: WebField, value: string | null) =>
    setParams((prev) => {
      const next = new URLSearchParams(prev);
      const same = filters.some((f) => f.field === field && f.value === value);
      next.delete('filter');
      for (const f of filters) if (f.field !== field) next.append('filter', `${f.field}:${f.value}`);
      if (value !== null && !same) next.append('filter', `${field}:${value}`);
      return next;
    });

  if (names.data && names.data.event_names.length === 0) return <Setup />;
  const live = web.data?.live_visitors ?? 0;

  return (
    <>
      <PageHeader
        title="Overview"
        actions={
          <>
            {live > 0 && (
              <span className="mr-2 flex items-center gap-2 text-sm text-muted">
                <span className="h-2 w-2 rounded-full bg-positive" aria-hidden="true" />
                {plural(live, 'visitor')} in the last 5 minutes
              </span>
            )}
            <TimeZoneButton />
            <RangePicker />
          </>
        }
      />
      {filters.length > 0 && (
        <div className="mb-4 flex flex-wrap items-center gap-2">
          {filters.map((f) => (
            <button
              key={f.field}
              type="button"
              onClick={() => setFilter(f.field, null)}
              aria-label={`Remove filter ${FIELD_NAMES[f.field]} is ${f.value}`}
              className="flex max-w-full items-center gap-1.5 rounded-lg bg-primary/12 py-1.5 pl-3 pr-2 text-xs text-accent transition-colors hover:bg-primary/20 dark:bg-primary/25"
            >
              <span className="truncate">
                {FIELD_NAMES[f.field]} is <strong>{f.field === 'country' ? countryName(f.value) : f.value}</strong>
              </span>
              <X className="h-3.5 w-3.5 shrink-0" />
            </button>
          ))}
        </div>
      )}
      {web.isError && !web.data ? (
        <Card><ErrorState error={web.error} onRetry={web.refetch} /></Card>
      ) : !web.data ? (
        <OverviewSkeleton />
      ) : web.data.kpis.total_events === 0 && !web.data.kpis.has_previous ? (
        <Card><EmptyState title="Nothing in this period" description={filters.length ? 'No event matches these filters. Remove one, or pick a longer range.' : 'Pick a longer range to see earlier events.'} /></Card>
      ) : (
        <div className={cn('transition-opacity', web.isPlaceholderData && 'opacity-60')}>
          <WebReport report={web.data} onFilter={setFilter} />
        </div>
      )}
    </>
  );
}

function OverviewSkeleton() {
  return (
    <div className="animate-pulse space-y-4" role="status" aria-label="Loading">
      <Card className="h-[417px]" />
      <div className="grid gap-4 md:grid-cols-2">
        <Card className="h-96" />
        <Card className="h-96" />
      </div>
    </div>
  );
}
