# Query with SQL

`run_sql` runs one `SELECT` or `WITH` in SQLite, over one project only: there is no project column. It stops after 5 seconds and 1,000 rows. Aggregate in the query, and filter by time first.

Times are Unix milliseconds. Last 7 days: `timestamp >= (unixepoch() - 7*86400) * 1000`. A day: `date(timestamp/1000, 'unixepoch')`, in UTC.

A property: `json_extract(properties_json, '$.plan')`. A key with a dollar or a dash needs quotes: `json_extract(properties_json, '$."$title"')`.

## Tables

- `events`: id, event_name, distinct_id, session_id, url, pathname, referrer, utm_source, utm_medium, utm_campaign, device_type, browser, os, country, properties_json, timestamp, group_0 to group_4
- `persons`: id, properties_json, first_seen_at, last_seen_at
- `person_distinct_ids`: distinct_id, person_id, created_at
- `group_type_mapping`: group_type, group_index (index 0 is the column `group_0` of events)
- `groups`: group_type, group_key, properties_json, updated_at
- `replays`: id, session_id, distinct_id, started_at, ended_at, duration_ms, events_count, has_errors
- `error_issues`: id, fingerprint, type, title, culprit, status, release, first_seen_at, last_seen_at, occurrences
- `error_events`: id, issue_id, message, distinct_id, session_id, url, browser, os, release, active_flags_json, timestamp

## People, not ids

One person can have several distinct ids. To count people, join them:

```sql
SELECT date(e.timestamp/1000, 'unixepoch') AS day, COUNT(DISTINCT COALESCE(d.person_id, e.distinct_id)) AS people
FROM events e LEFT JOIN person_distinct_ids d ON d.distinct_id = e.distinct_id
WHERE e.event_name = 'signup' AND e.timestamp >= (unixepoch() - 30*86400) * 1000
GROUP BY day ORDER BY day
```

## People with the most errors

```sql
SELECT distinct_id, COUNT(*) AS errors, COUNT(DISTINCT issue_id) AS kinds
FROM error_events WHERE timestamp >= (unixepoch() - 7*86400) * 1000
GROUP BY distinct_id ORDER BY errors DESC LIMIT 20
```
