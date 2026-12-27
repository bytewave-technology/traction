# Answer a question about the data

1. `list_event_names`. Pick the events by their exact names. `list_event_definitions` says what the team wrote about them.
2. `describe_event` for each event you filter or break down: it gives the property keys and real values.
3. Pick the query by the question:
   - How many, how much, over time, by plan or country: `query_trends`
   - Traffic of a site, top pages and sources: `get_web_analytics`
   - How many get from A to B, and where they stop: `query_funnel`
   - Do they come back: `query_retention`
   - What do they do next: `query_paths`
   - On how many days do they use it: `query_stickiness`
   - Anything else: `run_sql`, after the sql guide
4. Check the number before you give it: is the last day still running, is internal traffic in it (`filter_test_accounts`), is the sample small?
5. Say the number, its period and what it counts (events, people, sessions or groups). Say what you do not know.

## Counting right

- `total` counts events, `unique_users` counts people. Most questions are about people.
- A rate is a formula over two series: series A `$pageview` and B `signup`, both `unique_users`, formula `B / A * 100`.
- For customers that are companies, count groups: `unique_groups` with `math_group_type`, or `group_type` in funnels and retention.
- Compare whole periods. `compare_to_previous` does it for you.

## Example: share of visitors that sign up, by source

```json
{"series":[{"event":"$pageview","math":"unique_users"},{"event":"signup","math":"unique_users"}],"formulas":["B / A * 100"],"breakdown":"$utm_source","range":"30d","interval":"week"}
```

## Keep it

When the answer is worth coming back to, save it with `create_insight`, with the same arguments as `query_config`, on a dashboard. Give the person the url.
