import { useCallback, useEffect, useState } from 'react';
import { Radio, RefreshCw, Search, X } from 'lucide-react';
import { api, type EventRecord } from '@/lib/api';
import { useApp } from '@/context/AppContext';
import { formatRelativeTime } from '@/lib/utils';
import { Button } from '@/components/ui/button';
import { Input } from '@/components/ui/input';
import { Badge, Card } from '@/components/ui/badge';

export function EventsPage() {
  const { currentProject, range } = useApp();
  const [events, setEvents] = useState<EventRecord[]>([]);
  const [total, setTotal] = useState(0);
  const [eventNames, setEventNames] = useState<string[]>([]);
  const [loading, setLoading] = useState(true);
  const [live, setLive] = useState(true);

  const [search, setSearch] = useState('');
  const [eventFilter, setEventFilter] = useState('');
  const [distinctFilter, setDistinctFilter] = useState('');
  const [selected, setSelected] = useState<EventRecord | null>(null);

  const load = useCallback(async () => {
    if (!currentProject) return;
    try {
      const [evRes, namesRes] = await Promise.all([
        api.listEvents(currentProject.id, {
          range,
          event_name: eventFilter || undefined,
          distinct_id: distinctFilter || undefined,
          search: search || undefined,
          limit: 80,
        }),
        api.listEventNames(currentProject.id, range),
      ]);
      setEvents(evRes.events || []);
      setTotal(evRes.total || 0);
      setEventNames(namesRes.event_names || []);
    } finally {
      setLoading(false);
    }
  }, [currentProject, range, eventFilter, distinctFilter, search]);

  useEffect(() => {
    setLoading(true);
    load();
  }, [load]);

  // Auto-refresh live feed every 4s when enabled
  useEffect(() => {
    if (!live || !currentProject) return;
    const id = setInterval(() => {
      load();
    }, 4000);
    return () => clearInterval(id);
  }, [live, currentProject, load]);

  if (!currentProject) return null;

  const formatProps = (raw: string) => {
    try {
      return JSON.stringify(JSON.parse(raw || '{}'), null, 2);
    } catch {
      return raw || '{}';
    }
  };

  return (
    <div className="space-y-4">
      <div className="flex flex-wrap items-center justify-between gap-3">
        <div>
          <h1 className="text-base font-semibold tracking-tight text-foreground">Events Explorer</h1>
          <p className="text-xs text-muted">
            Real-time event stream ({total.toLocaleString()} events in window). Click any row to
            inspect JSON payload.
          </p>
        </div>
        <div className="flex items-center gap-2">
          <Button
            variant={live ? 'secondary' : 'outline'}
            size="sm"
            onClick={() => setLive((v) => !v)}
          >
            <Radio className={`h-3.5 w-3.5 ${live ? 'text-positive animate-pulse' : 'text-subtle'}`} />
            {live ? 'Live (4s)' : 'Paused'}
          </Button>
          <Button variant="secondary" size="sm" onClick={load}>
            <RefreshCw className={`h-3.5 w-3.5 ${loading ? 'animate-spin' : ''}`} />
            Refresh
          </Button>
        </div>
      </div>

      {/* Filters */}
      <div className="grid gap-2 sm:grid-cols-3">
        <div className="relative">
          <Search className="pointer-events-none absolute left-2.5 top-2 h-3.5 w-3.5 text-subtle" />
          <Input
            data-global-search="true"
            value={search}
            onChange={(e) => setSearch(e.target.value)}
            placeholder="Search events, paths, JSON... (/)"
            className="pl-8"
          />
        </div>
        <select
          value={eventFilter}
          onChange={(e) => setEventFilter(e.target.value)}
          className="h-8 rounded-md border border-border bg-surface px-2.5 font-mono text-xs text-foreground focus:border-primary/70 focus:outline-none"
        >
          <option value="">All event names</option>
          {eventNames.map((name) => (
            <option key={name} value={name}>
              {name}
            </option>
          ))}
        </select>
        <Input
          value={distinctFilter}
          onChange={(e) => setDistinctFilter(e.target.value)}
          placeholder="Filter by distinct_id..."
          className="font-mono"
        />
      </div>

      {/* Events Table */}
      <Card className="overflow-hidden">
        <div className="overflow-x-auto">
          <table className="w-full text-left text-xs">
            <thead className="border-b border-border bg-surface-elevated text-[11px] text-muted">
              <tr>
                <th className="px-3.5 py-2.5 font-medium">Event</th>
                <th className="px-3.5 py-2.5 font-medium">Distinct ID</th>
                <th className="px-3.5 py-2.5 font-medium">Path</th>
                <th className="px-3.5 py-2.5 font-medium">Client</th>
                <th className="px-3.5 py-2.5 font-medium text-right">Time</th>
              </tr>
            </thead>
            <tbody className="divide-y divide-border">
              {events.length === 0 ? (
                <tr>
                  <td colSpan={5} className="px-4 py-12 text-center text-xs text-subtle">
                    {loading ? 'Loading events...' : 'No events match your current filters.'}
                  </td>
                </tr>
              ) : (
                events.map((ev) => (
                  <tr
                    key={ev.id}
                    onClick={() => setSelected(ev)}
                    className={`cursor-pointer transition-colors hover:bg-surface-elevated/70 ${
                      selected?.id === ev.id ? 'bg-primary/10' : ''
                    }`}
                  >
                    <td className="px-3.5 py-2.5 font-mono text-[11px] font-medium text-primary">
                      {ev.event_name}
                    </td>
                    <td className="px-3.5 py-2.5 font-mono text-[11px] text-muted max-w-[180px] truncate">
                      {ev.distinct_id}
                    </td>
                    <td className="px-3.5 py-2.5 font-mono text-[11px] text-foreground max-w-[220px] truncate">
                      {ev.pathname || '/'}
                    </td>
                    <td className="px-3.5 py-2.5 text-[11px] text-muted">
                      {ev.browser} • {ev.os}
                    </td>
                    <td className="px-3.5 py-2.5 text-right font-mono text-[11px] text-subtle tabular-nums whitespace-nowrap">
                      {formatRelativeTime(ev.timestamp)}
                    </td>
                  </tr>
                ))
              )}
            </tbody>
          </table>
        </div>
      </Card>

      {/* Slide-over Properties Drawer */}
      {selected && (
        <div
          className="fixed inset-0 z-50 flex justify-end bg-black/45 backdrop-blur-sm"
          onClick={() => setSelected(null)}
        >
          <div
            className="flex h-full w-full max-w-md flex-col border-l border-border-strong bg-surface text-foreground shadow-2xl"
            onClick={(e) => e.stopPropagation()}
          >
            <div className="flex items-center justify-between border-b border-border px-5 py-3.5">
              <div>
                <div className="font-mono text-xs font-semibold text-primary">
                  {selected.event_name}
                </div>
                <div className="font-mono text-[10px] text-subtle">
                  {new Date(selected.timestamp).toISOString()}
                </div>
              </div>
              <Button variant="ghost" size="icon" onClick={() => setSelected(null)}>
                <X className="h-4 w-4" />
              </Button>
            </div>

            <div className="flex-1 space-y-4 overflow-y-auto p-5 text-xs">
              <div className="grid grid-cols-2 gap-2.5">
                {[
                  { k: 'Event ID', v: selected.id },
                  { k: 'Distinct ID', v: selected.distinct_id },
                  { k: 'Session ID', v: selected.session_id || '—' },
                  { k: 'Path', v: selected.pathname || '/' },
                  { k: 'Referrer', v: selected.referrer || 'Direct' },
                  { k: 'Device', v: `${selected.device_type} / ${selected.browser}` },
                  { k: 'OS', v: selected.os },
                  { k: 'Country', v: selected.country },
                ].map((f) => (
                  <div
                    key={f.k}
                    className="rounded-md border border-border bg-background p-2.5"
                  >
                    <div className="text-[10px] text-subtle">{f.k}</div>
                    <div className="mt-0.5 truncate font-mono text-[11px] text-foreground">
                      {f.v}
                    </div>
                  </div>
                ))}
              </div>

              {(selected.utm_source || selected.utm_medium || selected.utm_campaign) && (
                <div className="flex flex-wrap gap-1.5">
                  {selected.utm_source && <Badge>utm_source={selected.utm_source}</Badge>}
                  {selected.utm_medium && <Badge>utm_medium={selected.utm_medium}</Badge>}
                  {selected.utm_campaign && <Badge>utm_campaign={selected.utm_campaign}</Badge>}
                </div>
              )}

              <div>
                <div className="mb-1.5 text-[11px] font-medium text-muted">Properties JSON</div>
                <pre className="overflow-x-auto rounded-lg border border-border bg-background p-3.5 font-mono text-[11px] leading-relaxed text-foreground">
                  {formatProps(selected.properties_json)}
                </pre>
              </div>
            </div>
          </div>
        </div>
      )}
    </div>
  );
}
