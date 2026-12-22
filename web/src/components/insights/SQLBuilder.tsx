import { useRef } from 'react';
import { Download, Play } from 'lucide-react';
import { api } from '@/lib/api';
import { useProjectQuery } from '@/lib/query';
import { downloadFile, plural, toCSV } from '@/lib/utils';
import { useProjectSettings } from '@/components/TimeZone';
import { Card } from '@/components/ui/badge';
import { Button } from '@/components/ui/button';
import { Textarea } from '@/components/ui/input';
import { DEFAULTS, useInsightConfig } from './config';
import { InsightResult } from './InsightResult';
import { SQLTableView } from './InsightView';

const runKey = /Mac|iPhone|iPad/.test(navigator.platform) ? '⌘ Enter' : 'Ctrl Enter';

// The tables a query may read: explorerTables in internal/store/sqlite/sql_explorer.go.
const TABLES: { name: string; about: string; columns: string[] }[] = [
  { name: 'events', about: 'One row per event', columns: ['id', 'event_name', 'distinct_id', 'session_id', 'url', 'pathname', 'referrer', 'utm_source', 'utm_medium', 'utm_campaign', 'device_type', 'browser', 'os', 'country', 'properties_json', 'timestamp', 'group_0', 'group_1', 'group_2', 'group_3', 'group_4'] },
  { name: 'persons', about: 'One row per person', columns: ['id', 'properties_json', 'first_seen_at', 'last_seen_at'] },
  { name: 'person_distinct_ids', about: 'The ids each person is known by', columns: ['distinct_id', 'person_id', 'created_at'] },
  { name: 'groups', about: 'Companies, workspaces and other groups', columns: ['group_type', 'group_key', 'properties_json', 'updated_at'] },
  { name: 'group_type_mapping', about: 'Which group_0…4 is which type', columns: ['group_type', 'group_index'] },
  { name: 'replays', about: 'Recorded visits', columns: ['id', 'session_id', 'distinct_id', 'started_at', 'ended_at', 'duration_ms', 'events_count', 'has_errors'] },
  { name: 'error_issues', about: 'Errors, grouped', columns: ['id', 'fingerprint', 'type', 'title', 'culprit', 'status', 'release', 'first_seen_at', 'last_seen_at', 'occurrences'] },
  { name: 'error_events', about: 'Each time an error happened', columns: ['id', 'issue_id', 'message', 'distinct_id', 'session_id', 'url', 'browser', 'os', 'release', 'active_flags_json', 'timestamp'] },
];

const EXAMPLES = [
  { label: 'Events this week', query: DEFAULTS.sql.query },
  {
    label: 'People per flag variant',
    query: `SELECT json_extract(properties_json, '$.$feature_flag') AS flag,
       json_extract(properties_json, '$.$feature_flag_response') AS variant,
       COUNT(DISTINCT distinct_id) AS people
FROM events
WHERE event_name = '$feature_flag_called'
GROUP BY flag, variant
ORDER BY flag, people DESC`,
  },
  {
    label: 'Most frequent errors',
    query: `SELECT type, title, occurrences, status
FROM error_issues
ORDER BY occurrences DESC
LIMIT 20`,
  },
  {
    label: 'Newest people',
    query: `SELECT id, local_time(first_seen_at, 'UTC') AS first_seen, properties_json
FROM persons
ORDER BY first_seen_at DESC
LIMIT 50`,
  },
];

export function SQLBuilder() {
  const { config, settled, update, commit } = useInsightConfig(DEFAULTS.sql, true);
  const zone = useProjectSettings()?.timezone ?? 'UTC';
  const editor = useRef<HTMLTextAreaElement>(null);
  const text = settled.query.trim();
  const result = useProjectQuery(['insight', 'sql', settled.query], (pid) => api.runSQL(pid, settled.query), { enabled: text !== '', keepPrevious: false });
  const changed = config.query !== settled.query;

  const run = () => (changed ? commit() : result.refetch());

  const insert = (word: string) => {
    const el = editor.current;
    const start = el?.selectionStart ?? config.query.length;
    update({ query: config.query.slice(0, start) + word + config.query.slice(el?.selectionEnd ?? start) });
    requestAnimationFrame(() => {
      el?.focus();
      el?.setSelectionRange(start + word.length, start + word.length);
    });
  };

  return (
    <>
      <Card className="grid lg:grid-cols-[minmax(0,1fr)_260px]">
        <div className="p-4 sm:p-5">
          <div className="mb-3 flex flex-wrap items-center gap-x-4 gap-y-1.5 text-sm">
            <span className="text-muted">Examples</span>
            {EXAMPLES.map((x) => (
              <button
                key={x.label}
                type="button"
                className="link"
                onClick={() => {
                  update({ query: x.query });
                  commit();
                }}
              >
                {x.label}
              </button>
            ))}
          </div>
          <Textarea
            ref={editor}
            aria-label="SQL query"
            rows={11}
            spellCheck={false}
            autoCapitalize="off"
            autoCorrect="off"
            wrap="off"
            value={config.query}
            onChange={(e) => update({ query: e.target.value })}
            onKeyDown={(e) => {
              if (e.key === 'Enter' && (e.ctrlKey || e.metaKey)) {
                e.preventDefault();
                run();
              }
            }}
            className="resize-y font-mono text-xs leading-5"
          />
          <div className="mt-3 flex flex-wrap items-center gap-3">
            <Button onClick={run} disabled={!config.query.trim() || result.isFetching}>
              <Play className="h-4 w-4" /> {result.isFetching ? 'Running…' : 'Run'}
            </Button>
            <span className="text-xs text-muted">
              <kbd className="kbd-badge px-1.5">{runKey}</kbd> SQLite, read only, up to 500 rows. Times are in milliseconds: <code>local_time(timestamp, '{zone}')</code> writes one as a date.
            </span>
          </div>
        </div>
        <div className="border-t border-border p-4 lg:max-h-[390px] lg:overflow-y-auto lg:border-l lg:border-t-0">
          <h2 className="mb-1.5 text-sm">Tables</h2>
          {TABLES.map((t) => (
            <details key={t.name}>
              <summary className="cursor-pointer rounded py-1 text-sm marker:text-subtle" title={t.about}>{t.name}</summary>
              <div className="mb-2 ml-3.5 border-l border-border pl-3">
                <p className="mb-1 text-xs text-muted">{t.about}</p>
                {t.columns.map((c) => (
                  <button key={c} type="button" title={`Insert ${c}`} className="block w-full truncate rounded py-0.5 text-left text-xs text-muted hover:text-accent" onClick={() => insert(c)}>
                    {c}
                  </button>
                ))}
              </div>
            </details>
          ))}
        </div>
      </Card>
      <InsightResult
        kind="sql"
        title="Query result"
        query={result}
        config={{ query: settled.query }}
        hint={text ? undefined : 'Write a query and run it.'}
        actions={
          result.data && (
            <Button variant="secondary" onClick={() => downloadFile('query.csv', toCSV(result.data.columns, result.data.rows), 'text/csv')}>
              <Download className="h-4 w-4" /> CSV
            </Button>
          )
        }
      >
        {(r) => (
          <>
            <p className="mb-3 text-xs text-muted">
              {r.truncated ? `The first ${plural(r.row_count, 'row')}` : plural(r.row_count, 'row')} in {r.duration_ms} ms
              {changed && '. The query above has changed since.'}
            </p>
            <SQLTableView result={r} className="max-h-[560px]" />
          </>
        )}
      </InsightResult>
    </>
  );
}
