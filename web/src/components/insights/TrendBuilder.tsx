import { Plus, X } from 'lucide-react';
import { api, type ChartDisplay, type TrendMath, type TrendSeries } from '@/lib/api';
import { useProjectQuery } from '@/lib/query';
import { plural } from '@/lib/utils';
import { useApp } from '@/context/AppContext';
import { Card } from '@/components/ui/badge';
import { Button } from '@/components/ui/button';
import { Field, Input, Select } from '@/components/ui/input';
import { Segmented } from '@/components/ui/page';
import { activeFilters, DEFAULTS, eventLabel, trendsRequest, useInsightConfig, type TrendsConfig } from './config';
import { breakdownLabel, BreakdownPicker, capital, EventPicker, Options, PickOrType, Toggle, useGroupTypes, usePropertyNames } from './fields';
import { InsightResult } from './InsightResult';
import { TrendView } from './InsightView';
import { PropertyFiltersEditor } from './PropertyFiltersEditor';

const MAX_SERIES = 10;
const letter = (i: number) => String.fromCharCode(65 + i);
const PROPERTY_MATH: TrendMath[] = ['sum', 'avg', 'min', 'max'];

const MATH_NAMES: Record<string, string> = {
  total: 'Times it happened', unique_users: 'People', unique_sessions: 'Visits',
  sum: 'Sum of a property', avg: 'Average of a property', min: 'Lowest of a property', max: 'Highest of a property',
};

function title(c: TrendsConfig) {
  const names = [...new Set(c.series.filter((s) => s.event).map((s) => s.name || eventLabel(s.event)))].join(' and ') || 'Trend';
  return c.breakdown ? `${names} by ${breakdownLabel(c.breakdown).toLowerCase()}` : names;
}

export function TrendBuilder() {
  const { range } = useApp();
  const { config, settled, update } = useInsightConfig(DEFAULTS.trends);
  const groupTypes = useGroupTypes();
  const properties = usePropertyNames().event.map((p) => ({ value: p, label: p }));

  const request = trendsRequest(settled, range);
  // How it is drawn is not part of the question: changing it asks nothing.
  const { display, ...question } = request;
  const complete = request.series.length > 0 && request.series.every((s) => !PROPERTY_MATH.includes(s.math) || s.math_property?.trim());
  const query = useProjectQuery(['insight', 'trends', question], (pid) => api.trends(pid, request), { enabled: complete });

  const setSeries = (at: number, patch: Partial<TrendSeries>) =>
    update({ series: config.series.map((s, i) => (i === at ? { ...s, ...patch } : s)) });

  return (
    <>
      <Card className="space-y-4 p-4 sm:p-5">
        <div className="space-y-2">
          {config.series.map((s, i) => (
            <div key={i} className="flex items-start gap-2">
              {(config.series.length > 1 || config.formulas.length > 0) && (
                <span className="mt-1.5 flex h-6 w-6 shrink-0 items-center justify-center rounded-md bg-secondary text-xs font-medium">{letter(i)}</span>
              )}
              <div className="grid min-w-0 flex-1 gap-2 sm:flex">
                <EventPicker label={`Event ${letter(i)}`} value={s.event} onChange={(event) => setSeries(i, { event, name: undefined })} className="sm:w-64" />
                <Select
                  aria-label={`What to count of event ${letter(i)}`}
                  className="sm:w-52"
                  value={s.math === 'unique_groups' ? `unique_groups:${s.math_group_type ?? ''}` : s.math}
                  onChange={(e) => {
                    const [math, group] = e.target.value.split(':');
                    setSeries(i, { math: math as TrendMath, math_group_type: group });
                  }}
                >
                  {['total', 'unique_users', 'unique_sessions'].map((m) => <option key={m} value={m}>{MATH_NAMES[m]}</option>)}
                  {groupTypes.map((g) => <option key={g.group_type} value={`unique_groups:${g.group_type}`}>{capital(g.group_type)}s</option>)}
                  {PROPERTY_MATH.map((m) => <option key={m} value={m}>{MATH_NAMES[m]}</option>)}
                </Select>
                {PROPERTY_MATH.includes(s.math) && (
                  <PickOrType
                    label={`Property of event ${letter(i)}`}
                    value={s.math_property ?? ''}
                    onChange={(math_property) => setSeries(i, { math_property })}
                    groups={[{ options: properties }]}
                    placeholder="Choose a property…"
                    other="Type a property…"
                    className="sm:w-52"
                  />
                )}
              </div>
              {config.series.length > 1 && (
                <Button variant="ghost" size="icon" className="mt-0.5" title={`Remove event ${letter(i)}`} onClick={() => update({ series: config.series.filter((_, x) => x !== i) })}>
                  <X className="h-4 w-4" />
                </Button>
              )}
            </div>
          ))}
        </div>
        <div className="flex flex-wrap items-end justify-between gap-x-4 gap-y-3">
          {config.series.length < MAX_SERIES ? (
            <Button variant="secondary" onClick={() => update({ series: [...config.series, { event: '', math: 'total' }] })}>
              <Plus className="h-4 w-4" /> Compare another event
            </Button>
          ) : (
            <span />
          )}
          <div className="flex flex-wrap items-center gap-3">
            <label className="flex items-center gap-2 text-sm">
              <span className="shrink-0 text-muted">Split by</span>
              <BreakdownPicker value={config.breakdown} onChange={(breakdown) => update({ breakdown })} className="w-44" />
            </label>
            <Segmented<ChartDisplay>
              label="Show as"
              value={config.display}
              onChange={(d) => update({ display: d })}
              options={[{ value: 'line', label: 'Line' }, { value: 'bar', label: 'Bars' }, { value: 'number', label: 'Number' }, { value: 'table', label: 'Table' }]}
            />
          </div>
        </div>
        <Options
          summary={[
            config.interval && `by ${config.interval}`,
            config.compare_to_previous && 'compared with the period before',
            config.formulas[0] && `formula ${config.formulas[0]}`,
            activeFilters(config.filters).length > 0 && plural(activeFilters(config.filters).length, 'filter'),
            config.filter_test_accounts && 'test accounts hidden',
          ]}
        >
          <PropertyFiltersEditor filters={config.filters} onChange={(filters) => update({ filters })} />
          <div className="grid gap-4 sm:grid-cols-2 lg:grid-cols-3">
            <Field label="One point for each">
              <Select value={config.interval} onChange={(e) => update({ interval: e.target.value as TrendsConfig['interval'] })}>
                <option value="">Automatic</option>
                <option value="hour">Hour</option>
                <option value="day">Day</option>
                <option value="week">Week</option>
                <option value="month">Month</option>
              </Select>
            </Field>
            <Field label="Formula" hint="Uses the letters of the events, as in B / A * 100">
              <Input
                value={config.formulas[0] ?? ''}
                placeholder="B / A * 100"
                onChange={(e) => update({ formulas: e.target.value ? [e.target.value, ...config.formulas.slice(1)] : config.formulas.slice(1) })}
              />
            </Field>
          </div>
          <div className="flex flex-wrap gap-x-6 gap-y-3">
            <Toggle label="Compare with the period before" checked={config.compare_to_previous} onChange={(v) => update({ compare_to_previous: v })} />
            <Toggle label="Hide test accounts" checked={config.filter_test_accounts} onChange={(v) => update({ filter_test_accounts: v })} />
          </div>
        </Options>
      </Card>
      <InsightResult
        kind="trends"
        title={title(settled)}
        query={query}
        config={{ ...request }}
        hint={complete ? undefined : request.series.length ? 'Choose the property to calculate with.' : 'Choose an event to see its trend.'}
      >
        {(report) => <TrendView report={report} display={display} height={300} />}
      </InsightResult>
    </>
  );
}
