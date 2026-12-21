import { api } from '@/lib/api';
import { useProjectQuery } from '@/lib/query';
import { Card } from '@/components/ui/badge';
import { Field, Select } from '@/components/ui/input';
import { capital, CohortPicker, CountBy, EventPicker, Options, Toggle, useCohorts } from './fields';
import { DEFAULTS, eventLabel, useInsightConfig, type RetentionConfig } from './config';
import { InsightResult } from './InsightResult';
import { RetentionView } from './InsightView';

const RANGES = [
  { value: '7d', label: 'Last 7 days' },
  { value: '14d', label: 'Last 14 days' },
  { value: '30d', label: 'Last 30 days' },
  { value: '90d', label: 'Last 90 days' },
  { value: '6m', label: 'Last 6 months' },
  { value: '12m', label: 'Last 12 months' },
];

export function RetentionBuilder() {
  const { config, settled, update } = useInsightConfig(DEFAULTS.retention);
  const cohorts = useCohorts();
  const query = useProjectQuery(['insight', 'retention', settled], (pid) =>
    api.queryRetention(pid, settled.range, settled.periods, settled.granularity, {
      start_event: settled.start_event.trim() || undefined,
      return_event: settled.return_event.trim() || undefined,
      cohort_id: settled.cohort_id || undefined,
      group_type: settled.group_type || undefined,
      filter_test_accounts: settled.filter_test_accounts,
    })
  );
  const every = { day: 'Daily', week: 'Weekly', month: 'Monthly' }[settled.granularity];

  return (
    <>
      <Card className="space-y-4 p-4 sm:p-5">
        <p className="text-sm text-muted">
          Of the people who start in the same {config.granularity}, how many come back in the {config.granularity}s after?
        </p>
        <div className="grid gap-4 sm:grid-cols-2 lg:grid-cols-4">
          <Field label="They start when they do"><EventPicker label="Event that starts" value={config.start_event} onChange={(start_event) => update({ start_event })} empty="Anything" /></Field>
          <Field label="They come back when they do"><EventPicker label="Event that counts as coming back" value={config.return_event} onChange={(return_event) => update({ return_event })} empty="Anything" /></Field>
          <Field label="Group by">
            <Select value={config.granularity} onChange={(e) => update({ granularity: e.target.value as RetentionConfig['granularity'] })}>
              <option value="day">Day</option>
              <option value="week">Week</option>
              <option value="month">Month</option>
            </Select>
          </Field>
          <Field label="Dates">
            <Select value={config.range} onChange={(e) => update({ range: e.target.value })}>
              {RANGES.map((r) => <option key={r.value} value={r.value}>{r.label}</option>)}
              {!RANGES.some((r) => r.value === config.range) && <option value={config.range}>{config.range}</option>}
            </Select>
          </Field>
        </div>
        <Options
          summary={[
            `up to ${config.periods} ${config.granularity}s`,
            config.group_type && `counting ${config.group_type}s`,
            config.cohort_id && `only ${cohorts.find((c) => c.id === config.cohort_id)?.name ?? 'a cohort'}`,
            config.filter_test_accounts && 'test accounts hidden',
          ]}
        >
          <div className="grid gap-4 sm:grid-cols-2 lg:grid-cols-4">
            <Field label="How far to follow them">
              <Select value={config.periods} onChange={(e) => update({ periods: Number(e.target.value) })}>
                {[...new Set([4, 6, 8, 12, config.periods])].sort((a, b) => a - b).map((n) => <option key={n} value={n}>{n} {config.granularity}s</option>)}
              </Select>
            </Field>
            <Field label="Count"><CountBy value={config.group_type} onChange={(group_type) => update({ group_type })} /></Field>
            <Field label="Only this cohort"><CohortPicker value={config.cohort_id} onChange={(cohort_id) => update({ cohort_id })} /></Field>
          </div>
          <Toggle label="Hide test accounts" checked={config.filter_test_accounts} onChange={(v) => update({ filter_test_accounts: v })} />
        </Options>
      </Card>
      <InsightResult
        kind="retention"
        title={`${every} retention${settled.start_event ? ` from ${eventLabel(settled.start_event).toLowerCase()}` : ''}`}
        query={query}
        config={{ ...settled }}
      >
        {(report) => <RetentionView report={report} granularity={settled.granularity} unit={settled.group_type ? `${capital(settled.group_type)}s` : 'People'} />}
      </InsightResult>
    </>
  );
}
