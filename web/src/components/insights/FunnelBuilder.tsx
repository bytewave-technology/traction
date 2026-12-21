import { useMemo } from 'react';
import { Link } from 'react-router-dom';
import { ArrowDown, ArrowUp, CirclePlay, Plus, X } from 'lucide-react';
import { api, type FunnelBreakdownReport } from '@/lib/api';
import { useProjectQuery } from '@/lib/query';
import { useProjectPath } from '@/lib/url';
import { formatDurationMs, formatRelativeTime, plural } from '@/lib/utils';
import { useApp } from '@/context/AppContext';
import { Card } from '@/components/ui/badge';
import { Button } from '@/components/ui/button';
import { Field, Select } from '@/components/ui/input';
import { SkeletonRows } from '@/components/ui/page';
import { activeFilters, DEFAULTS, defaultFunnel, eventLabel, funnelRequest, useInsightConfig, type FunnelConfig } from './config';
import { BreakdownPicker, CohortPicker, CountBy, EventPicker, Options, Toggle, useCohorts, useEventNames } from './fields';
import { InsightResult } from './InsightResult';
import { FunnelBreakdown, FunnelView } from './InsightView';
import { PropertyFiltersEditor } from './PropertyFiltersEditor';

const MAX_STEPS = 8;
const WINDOWS = [
  { label: 'Any time in the period', seconds: 0 },
  { label: '1 hour', seconds: 3600 },
  { label: '24 hours', seconds: 86400 },
  { label: '7 days', seconds: 604800 },
  { label: '30 days', seconds: 2592000 },
];

/** The first funnel is made of the project's own events, so wait for them. */
export function FunnelBuilder() {
  const names = useEventNames();
  const list = names.data?.event_names;
  const defaults = useMemo<FunnelConfig>(() => ({ ...DEFAULTS.funnel, steps: defaultFunnel(list ?? []) }), [list]);
  if (names.isPending) return <Card><SkeletonRows /></Card>;
  return <Builder defaults={defaults} />;
}

function Builder({ defaults }: { defaults: FunnelConfig }) {
  const { range } = useApp();
  const { config, settled, update } = useInsightConfig(defaults);
  const cohorts = useCohorts();
  const request = funnelRequest(settled, range);
  const complete = request.steps.length >= 2;
  const query = useProjectQuery(['insight', 'funnel', request], (pid) => api.queryFunnel(pid, request), { enabled: complete });
  const unit = settled.group_type ? `${settled.group_type}s` : 'people';

  const setSteps = (steps: string[]) => update({ steps });
  const swap = (a: number, b: number) => {
    const next = [...config.steps];
    [next[a], next[b]] = [next[b], next[a]];
    setSteps(next);
  };

  return (
    <>
      <Card className="space-y-4 p-4 sm:p-5">
        <p className="text-sm text-muted">Pick the events people go through, in order. The funnel shows how many get from each one to the next, and where they stop.</p>
        <ol className="space-y-2">
          {config.steps.map((step, i) => (
            <li key={i} className="flex items-center gap-2">
              <span className="flex h-6 w-6 shrink-0 items-center justify-center rounded-full bg-secondary text-xs font-medium tabular-nums">{i + 1}</span>
              <EventPicker label={`Step ${i + 1}`} value={step} onChange={(v) => setSteps(config.steps.map((s, x) => (x === i ? v : s)))} className="min-w-0 sm:max-w-sm" />
              <div className="flex shrink-0">
                <Button variant="ghost" size="icon" title={`Move step ${i + 1} up`} disabled={i === 0} onClick={() => swap(i, i - 1)}><ArrowUp className="h-4 w-4" /></Button>
                <Button variant="ghost" size="icon" title={`Move step ${i + 1} down`} disabled={i === config.steps.length - 1} onClick={() => swap(i, i + 1)}><ArrowDown className="h-4 w-4" /></Button>
                <Button variant="ghost" size="icon" title={`Remove step ${i + 1}`} disabled={config.steps.length <= 2} onClick={() => setSteps(config.steps.filter((_, x) => x !== i))}><X className="h-4 w-4" /></Button>
              </div>
            </li>
          ))}
        </ol>
        <div className="flex flex-wrap items-center justify-between gap-3">
          {config.steps.length < MAX_STEPS ? (
            <Button variant="secondary" onClick={() => setSteps([...config.steps, ''])}><Plus className="h-4 w-4" /> Add step</Button>
          ) : (
            <span />
          )}
          <label className="flex items-center gap-2 text-sm">
            <span className="shrink-0 text-muted">Split by</span>
            <BreakdownPicker value={config.breakdown} onChange={(breakdown) => update({ breakdown })} className="w-44" />
          </label>
        </div>
        <Options
          summary={[
            config.group_type && `counting ${config.group_type}s`,
            config.order_mode === 'any' && 'in any order',
            config.window_seconds > 0 && `within ${WINDOWS.find((w) => w.seconds === config.window_seconds)?.label ?? plural(config.window_seconds, 'second')}`,
            config.cohort_id && `only ${cohorts.find((c) => c.id === config.cohort_id)?.name ?? 'a cohort'}`,
            activeFilters(config.filters).length > 0 && plural(activeFilters(config.filters).length, 'filter'),
            config.filter_test_accounts && 'test accounts hidden',
          ]}
        >
          <PropertyFiltersEditor filters={config.filters} onChange={(filters) => update({ filters })} />
          <div className="grid gap-4 sm:grid-cols-2 lg:grid-cols-4">
            <Field label="Time to finish">
              <Select value={config.window_seconds} onChange={(e) => update({ window_seconds: Number(e.target.value) })}>
                {WINDOWS.map((w) => <option key={w.seconds} value={w.seconds}>{w.label}</option>)}
                {!WINDOWS.some((w) => w.seconds === config.window_seconds) && <option value={config.window_seconds}>{config.window_seconds} seconds</option>}
              </Select>
            </Field>
            <Field label="Order of the steps">
              <Select value={config.order_mode} onChange={(e) => update({ order_mode: e.target.value as FunnelConfig['order_mode'] })}>
                <option value="strict">One after the other</option>
                <option value="any">Any order</option>
              </Select>
            </Field>
            <Field label="Count"><CountBy value={config.group_type} onChange={(group_type) => update({ group_type })} /></Field>
            <Field label="Only this cohort"><CohortPicker value={config.cohort_id} onChange={(cohort_id) => update({ cohort_id })} /></Field>
          </div>
          <Toggle label="Hide test accounts" checked={config.filter_test_accounts} onChange={(v) => update({ filter_test_accounts: v })} />
        </Options>
      </Card>
      <InsightResult
        kind="funnel"
        title={request.steps.map(eventLabel).join(' → ') || 'Funnel'}
        query={query}
        config={{ ...request }}
        hint={complete ? undefined : 'Choose at least two events.'}
      >
        {(report) => (
          <div className="space-y-8">
            <div className="max-w-3xl"><FunnelView report={report} unit={unit} /></div>
            {settled.breakdown && <FunnelBreakdown report={report} breakdown={settled.breakdown} />}
            <DroppedReplays report={report} range={range} />
          </div>
        )}
      </InsightResult>
    </>
  );
}

/** Recordings of visits that stopped at a step, to see why. */
function DroppedReplays({ report, range }: { report: FunnelBreakdownReport; range: string }) {
  const path = useProjectPath();
  const dropped = Object.entries(report.drop_off_sessions ?? {});
  const replays = useProjectQuery(['replays', range], (pid) => api.listReplays(pid, range, 500), { enabled: dropped.length > 0 });
  const bySession = new Map((replays.data?.replays ?? []).map((r) => [r.session_id, r]));
  const steps = dropped
    .map(([step, ids]) => ({ step: Number(step), found: [...new Set(ids)].flatMap((id) => bySession.get(id) ?? []).slice(0, 4) }))
    .filter((s) => s.found.length > 0);
  if (steps.length === 0) return null;
  return (
    <div>
      <h3 className="text-sm">Watch where people stopped</h3>
      <div className="mt-3 grid gap-x-8 gap-y-5 sm:grid-cols-2 lg:grid-cols-3">
        {steps.map(({ step, found }) => (
          <div key={step} className="min-w-0">
            <p className="mb-1.5 truncate text-xs text-muted">Before {eventLabel(report.overall.steps[step]?.event_name ?? `step ${step + 1}`)}</p>
            <ul className="space-y-1">
              {found.map((r) => (
                <li key={r.id}>
                  <Link to={path(`replays/${r.id}`)} className="flex items-center gap-2 rounded-md py-1 text-sm hover:text-accent">
                    <CirclePlay className="h-4 w-4 shrink-0 text-accent" />
                    <span className="min-w-0 flex-1 truncate">{r.distinct_id}</span>
                    <span className="shrink-0 text-xs text-muted">{formatDurationMs(r.duration_ms)}, {formatRelativeTime(r.started_at)}</span>
                  </Link>
                </li>
              ))}
            </ul>
          </div>
        ))}
      </div>
    </div>
  );
}
