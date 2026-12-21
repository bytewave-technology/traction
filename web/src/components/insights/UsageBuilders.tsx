import { api } from '@/lib/api';
import { useProjectQuery } from '@/lib/query';
import { useApp } from '@/context/AppContext';
import { Card } from '@/components/ui/badge';
import { Select } from '@/components/ui/input';
import { Segmented } from '@/components/ui/page';
import { DEFAULTS, eventLabel, useInsightConfig } from './config';
import { EventPicker } from './fields';
import { InsightResult } from './InsightResult';
import { PathsView, StickinessView } from './InsightView';

export function PathsBuilder() {
  const { range } = useApp();
  const { config, settled, update } = useInsightConfig(DEFAULTS.paths);
  const query = useProjectQuery(['insight', 'paths', settled, range], (pid) => api.paths(pid, settled.mode, range, settled.max_steps));
  return (
    <>
      <Card className="flex flex-wrap items-center justify-between gap-x-6 gap-y-3 p-4 sm:px-5">
        <p className="text-sm text-muted">Where people go in a visit, one step at a time.</p>
        <div className="flex flex-wrap items-center gap-3">
          <Segmented label="Follow" value={config.mode} onChange={(mode) => update({ mode })} options={[{ value: 'pages', label: 'Pages' }, { value: 'events', label: 'Events' }]} />
          <Select aria-label="How many steps" className="w-32" value={config.max_steps} onChange={(e) => update({ max_steps: Number(e.target.value) })}>
            {[2, 3, 4, 5, 6].map((n) => <option key={n} value={n}>{n} steps</option>)}
          </Select>
        </div>
      </Card>
      <InsightResult kind="paths" title={settled.mode === 'pages' ? 'Paths through pages' : 'Paths through events'} query={query} config={{ ...settled, range }}>
        {(r) => <PathsView links={r.links ?? []} mode={settled.mode} />}
      </InsightResult>
    </>
  );
}

export function StickinessBuilder() {
  const { range } = useApp();
  const { config, settled, update } = useInsightConfig(DEFAULTS.stickiness);
  const event = settled.event_name.trim();
  const query = useProjectQuery(['insight', 'stickiness', event, range], (pid) => api.stickiness(pid, event, range));
  return (
    <>
      <Card className="flex flex-wrap items-center justify-between gap-x-6 gap-y-3 p-4 sm:px-5">
        <p className="text-sm text-muted">On how many different days each person was active: the further right, the more of a habit.</p>
        <label className="flex items-center gap-2 text-sm">
          <span className="shrink-0 text-muted">Active means</span>
          <EventPicker label="Event" value={config.event_name} onChange={(event_name) => update({ event_name })} empty="Any event" className="w-52" />
        </label>
      </Card>
      <InsightResult kind="stickiness" title={event ? `Days with ${eventLabel(event).toLowerCase()}` : 'Active days per person'} query={query} config={{ event_name: event, range }}>
        {(r) => <StickinessView buckets={r.buckets ?? []} />}
      </InsightResult>
    </>
  );
}
