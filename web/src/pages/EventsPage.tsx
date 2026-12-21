import { useEffect, useState } from 'react';
import { Link, useSearchParams } from 'react-router-dom';
import { ChevronLeft, ChevronRight, CirclePlay, Pause, Play, X } from 'lucide-react';
import { api, type EventRecord } from '@/lib/api';
import { eventLabel, usePeople, type KnownPerson } from '@/lib/activity';
import { useProjectQuery } from '@/lib/query';
import { useProjectPath, useUrlState } from '@/lib/url';
import { cn, countryName, formatDateTime, formatRelativeTime } from '@/lib/utils';
import { useApp } from '@/context/AppContext';
import { parseProperties, propertyRows, PropertyTable, SectionTitle, type PropertyRow } from '@/components/PropertyTable';
import { RangePicker } from '@/components/RangePicker';
import { SearchInput } from '@/components/SearchInput';
import { Who } from '@/components/Who';
import { Card } from '@/components/ui/badge';
import { Button } from '@/components/ui/button';
import { CopyButton } from '@/components/ui/copy-button';
import { Dialog, SheetBody, SheetContent, SheetFooter, SheetHeader } from '@/components/ui/dialog';
import { Select } from '@/components/ui/input';
import { EmptyState, ErrorState, PageHeader, SkeletonRows } from '@/components/ui/page';

const PAGE = 50;

export function EventsPage() {
  const { range } = useApp();
  const path = useProjectPath();
  const [search, setSearch] = useUrlState<string>('q', '');
  const [name, setName] = useUrlState<string>('event', '');
  const [person, setPerson] = useUrlState<string>('person', '');
  const [, setParams] = useSearchParams();
  const [live, setLive] = useState(true);
  const [page, setPage] = useState(0);
  const [selected, setSelected] = useState<EventRecord | null>(null);

  useEffect(() => setPage(0), [range, search, name, person]);

  const names = useProjectQuery(['event-names', range], (pid) => api.listEventNames(pid, range));
  const eventNames = names.data?.event_names ?? [];
  // A whole event name typed in the search means that event, not its text anywhere.
  const exact = eventNames.includes(search) ? search : '';
  const events = useProjectQuery(
    ['events', range, search, name, person, page],
    (pid) =>
      api.listEvents(pid, {
        range,
        event_name: name || exact || undefined,
        distinct_id: person || undefined,
        search: exact && !name ? undefined : search || undefined,
        limit: PAGE,
        offset: page * PAGE,
      }),
    // Older pages hold still, so a row does not move while it is being read.
    { refetchInterval: live && page === 0 ? 4000 : false }
  );
  const list = events.data?.events ?? [];
  const total = events.data?.total ?? 0;
  const people = usePeople([...list.map((e) => e.distinct_id), ...(selected ? [selected.distinct_id] : []), person]);
  const filtered = Boolean(search || name || person);

  return (
    <>
      <PageHeader
        title="Events"
        description="Everything your app sends, newest first."
        actions={
          <>
            <Button variant="secondary" size="sm" aria-pressed={live} onClick={() => setLive((v) => !v)} title={live ? 'Stop new events from appearing' : 'Show new events as they arrive'}>
              {live ? <Pause className="h-3.5 w-3.5" /> : <Play className="h-3.5 w-3.5" />}
              {live ? 'Pause' : 'Resume'}
            </Button>
            <RangePicker />
          </>
        }
      />

      <div className="mb-4 flex flex-wrap items-center gap-2">
        <SearchInput label="Search names, pages and properties" value={search} onChange={setSearch} suggestions={eventNames} className="sm:w-80" />
        <Select aria-label="Event" value={name} onChange={(e) => setName(e.target.value)} className="w-full sm:w-56">
          <option value="">All events</option>
          {name && !eventNames.includes(name) && <option value={name}>{eventLabel(name)}</option>}
          {eventNames.map((n) => (
            <option key={n} value={n}>{eventLabel(n)}</option>
          ))}
        </Select>
        {person && (
          <button
            type="button"
            onClick={() => setPerson(null)}
            aria-label={`Show everyone, not only ${people.get(person)?.name ?? person}`}
            className="flex h-9 max-w-full items-center gap-1.5 rounded-lg bg-primary/12 pl-3 pr-2 text-xs text-accent transition-colors hover:bg-primary/20 dark:bg-primary/25"
          >
            <span className="truncate">Person is <strong>{people.get(person)?.name ?? person}</strong></span>
            <X className="h-3.5 w-3.5 shrink-0" />
          </button>
        )}
        <span className="ml-auto flex items-center gap-2 text-xs tabular-nums text-muted" aria-live="off">
          {live && page === 0 && !events.isError && (
            <span className="relative flex h-2 w-2" aria-hidden="true">
              <span className="absolute inset-0 animate-ping rounded-full bg-positive/50" />
              <span className="relative h-2 w-2 rounded-full bg-positive" />
            </span>
          )}
          {events.data && `${total.toLocaleString('en-US')} ${total === 1 ? 'event' : 'events'}`}
        </span>
      </div>

      <Card className="overflow-hidden">
        {events.isError && !events.data ? (
          <ErrorState error={events.error} onRetry={events.refetch} />
        ) : !events.data ? (
          <SkeletonRows rows={10} />
        ) : list.length === 0 ? (
          <EmptyState
            title={filtered ? 'No event matches' : 'No events in this period'}
            description={filtered ? 'Try fewer words, or a longer range.' : 'Pick a longer range, or check that your app is sending events.'}
            action={
              filtered ? (
                <Button variant="secondary" onClick={() => setParams({ range })}>Clear the filters</Button>
              ) : (
                <Button variant="secondary" asChild><Link to={path('setup')}>See how to send events</Link></Button>
              )
            }
          />
        ) : (
          <table className={cn('w-full table-fixed text-sm transition-opacity', events.isPlaceholderData && 'opacity-60')}>
            <thead className="table-head">
              <tr>
                <th className="px-4 py-2.5 font-medium">Event</th>
                <th className="hidden px-4 py-2.5 font-medium sm:table-cell">Person</th>
                <th className="hidden px-4 py-2.5 font-medium md:table-cell">Page</th>
                <th className="hidden w-44 px-4 py-2.5 font-medium xl:table-cell">Browser</th>
                <th className="w-24 px-4 py-2.5 text-right font-medium">When</th>
              </tr>
            </thead>
            <tbody className="divide-y divide-border">
              {list.map((ev) => {
                const who = people.get(ev.distinct_id);
                return (
                  <tr key={ev.id} onClick={() => setSelected(ev)} className="cursor-pointer transition-colors hover:bg-surface-elevated">
                    <td className="px-4 py-2.5">
                      <button type="button" className="block max-w-full truncate text-left font-medium hover:text-accent" title={ev.event_name}>
                        {eventLabel(ev.event_name)}
                      </button>
                      <span className="block truncate text-xs text-muted sm:hidden">
                        {who?.name ?? 'Anonymous'}{ev.pathname && ` on ${ev.pathname}`}
                      </span>
                    </td>
                    <td className="hidden truncate px-4 py-2.5 sm:table-cell"><Who person={who} distinctId={ev.distinct_id} /></td>
                    <td className="hidden truncate px-4 py-2.5 text-muted md:table-cell" title={ev.pathname}>{ev.pathname}</td>
                    <td className="hidden truncate px-4 py-2.5 text-muted xl:table-cell">{[ev.browser, ev.os].filter(Boolean).join(', ')}</td>
                    <td className="whitespace-nowrap px-4 py-2.5 text-right text-xs tabular-nums text-muted" title={formatDateTime(ev.timestamp)}>
                      {formatRelativeTime(ev.timestamp)}
                    </td>
                  </tr>
                );
              })}
            </tbody>
          </table>
        )}
      </Card>

      {total > PAGE && (
        <div className="mt-3 flex items-center justify-end gap-2 text-xs tabular-nums text-muted">
          <span className="mr-1">
            {(page * PAGE + 1).toLocaleString('en-US')} to {Math.min(total, (page + 1) * PAGE).toLocaleString('en-US')} of {total.toLocaleString('en-US')}
          </span>
          <Button variant="secondary" size="sm" disabled={page === 0} onClick={() => setPage((p) => p - 1)}><ChevronLeft className="h-3.5 w-3.5" /> Newer</Button>
          <Button variant="secondary" size="sm" disabled={(page + 1) * PAGE >= total} onClick={() => setPage((p) => p + 1)}>Older <ChevronRight className="h-3.5 w-3.5" /></Button>
        </div>
      )}

      <Dialog open={selected !== null} onOpenChange={(o) => !o && setSelected(null)}>
        {selected && (
          <EventSheet
            event={selected}
            person={people.get(selected.distinct_id)}
            onFilterEvent={() => { setName(selected.event_name); setSelected(null); }}
            onFilterPerson={() => { setPerson(selected.distinct_id); setSelected(null); }}
          />
        )}
      </Dialog>
    </>
  );
}

function EventSheet({
  event,
  person,
  onFilterEvent,
  onFilterPerson,
}: {
  event: EventRecord;
  person?: KnownPerson;
  onFilterEvent: () => void;
  onFilterPerson: () => void;
}) {
  const { range } = useApp();
  const path = useProjectPath();
  const replays = useProjectQuery(['replays', range], (pid) => api.listReplays(pid, range));
  const replay = event.session_id ? replays.data?.replays.find((r) => r.session_id === event.session_id) : undefined;

  const props = parseProperties(event.properties_json);
  const own = propertyRows(props);
  const label = eventLabel(event.event_name);
  const details: PropertyRow[] = [
    {
      name: 'Person',
      value: event.distinct_id,
      show: person ? (
        <Link to={path(`persons/${person.id}`)} className="link">{person.name}</Link>
      ) : (
        <Who distinctId={event.distinct_id} />
      ),
    },
    { name: 'When', value: event.timestamp, show: `${formatDateTime(event.timestamp)} (${formatRelativeTime(event.timestamp)})` },
    { name: 'Page', value: event.url || event.pathname },
    { name: 'Came from', value: event.referrer, show: event.referrer || 'Direct' },
    { name: 'UTM source', value: event.utm_source },
    { name: 'UTM medium', value: event.utm_medium },
    { name: 'UTM campaign', value: event.utm_campaign },
    { name: 'Browser', value: event.browser },
    { name: 'System', value: event.os },
    { name: 'Device', value: event.device_type },
    { name: 'Country', value: event.country ? countryName(event.country) : '' },
    { name: 'Session ID', value: event.session_id },
    { name: 'Event ID', value: event.id },
  ].filter((r) => r.value !== '' && r.value !== undefined);

  return (
    <SheetContent>
      <SheetHeader title={label} description={label !== event.event_name ? <code>{event.event_name}</code> : formatRelativeTime(event.timestamp)} />
      <SheetBody>
        {replay && (
          <Button asChild variant="secondary" className="mb-5 w-full">
            <Link to={path(`replays/${replay.id}?at=${new Date(event.timestamp).getTime()}`)}><CirclePlay className="h-4 w-4" /> Watch this moment in the session replay</Link>
          </Button>
        )}
        <SectionTitle action={own.length > 0 && <CopyButton text={JSON.stringify(props, null, 2)} label="Copy as JSON" showText />}>Properties</SectionTitle>
        {own.length > 0 ? <PropertyTable rows={own} /> : <p className="text-sm text-muted">This event was sent without properties.</p>}
        <SectionTitle>Details</SectionTitle>
        <PropertyTable rows={details} />
      </SheetBody>
      <SheetFooter className="justify-start">
        <Button variant="secondary" size="sm" onClick={onFilterEvent}>Only this event</Button>
        <Button variant="secondary" size="sm" onClick={onFilterPerson}>Only this person</Button>
      </SheetFooter>
    </SheetContent>
  );
}
