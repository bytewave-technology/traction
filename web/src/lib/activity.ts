import { useCallback, useMemo } from 'react';
import { useLocation, useNavigate, useParams } from 'react-router-dom';
import { api, type Person } from '@/lib/api';
import { useProjectQuery } from '@/lib/query';

/** What the events the SDKs send on their own are called on screen. */
const EVENT_LABELS: Record<string, string> = {
  $pageview: 'Pageview',
  $pageleave: 'Left the page',
  $autocapture: 'Click',
  $feature_flag_called: 'Flag checked',
  $identify: 'Identified',
  $create_alias: 'ID linked',
  $groupidentify: 'Group updated',
  $exception: 'Error',
};

export const eventLabel = (name: string) => EVENT_LABELS[name] ?? name;

/** Who a person is, as people say it: their name, their email, or their id. */
export function personName(p: Pick<Person, 'id' | 'properties' | 'distinct_ids'>): string {
  return String(p.properties?.name || p.properties?.email || p.distinct_ids?.[0] || p.id);
}

export interface KnownPerson {
  id: string;
  name: string;
  email: string;
}

const quote = (s: string) => `'${s.replace(/'/g, "''")}'`;

/** The people behind some distinct ids. Ids without an entry are anonymous. */
export function usePeople(distinctIds: string[]): Map<string, KnownPerson> {
  const ids = [...new Set(distinctIds.filter(Boolean))].sort();
  const q = useProjectQuery(
    ['people-of', ids],
    (pid) =>
      api.runSQL(
        pid,
        `SELECT d.distinct_id, p.id, json_extract(p.properties_json, '$.name'), json_extract(p.properties_json, '$.email')
         FROM person_distinct_ids d JOIN persons p ON p.id = d.person_id
         WHERE d.distinct_id IN (${ids.map(quote).join(', ')})`
      ),
    { enabled: ids.length > 0 }
  );
  return useMemo(
    () =>
      new Map(
        (q.data?.rows ?? []).map(([distinct, id, name, email]) => [
          String(distinct),
          { id: String(id), name: String(name || email || distinct), email: String(email ?? '') },
        ])
      ),
    [q.data]
  );
}

/** Pageviews in each session, for lists of sessions. */
export function usePageCounts(sessionIds: string[]): Map<string, number> {
  const ids = [...new Set(sessionIds.filter(Boolean))].sort();
  const q = useProjectQuery(
    ['pages-of', ids],
    (pid) =>
      api.runSQL(
        pid,
        `SELECT session_id, COUNT(*) FROM events
         WHERE event_name = '$pageview' AND session_id IN (${ids.map(quote).join(', ')}) GROUP BY session_id`
      ),
    { enabled: ids.length > 0 }
  );
  return useMemo(() => new Map((q.data?.rows ?? []).map(([s, n]) => [String(s), Number(n)])), [q.data]);
}

/**
 * The item open on a list page lives in the path (/persons/per_…), so it can
 * be linked to. Closing goes back when the list is where it was opened from.
 */
export function useItemRoute(page: string) {
  const { projectId } = useParams();
  const { search, state } = useLocation();
  const navigate = useNavigate();
  const list = `/app/${projectId}/${page}`;
  const href = useCallback((id: string) => `${list}/${encodeURIComponent(id)}${search}`, [list, search]);
  const open = useCallback((id: string) => navigate(href(id), { state: { fromList: true } }), [navigate, href]);
  const fromList = Boolean((state as { fromList?: boolean } | null)?.fromList);
  const close = useCallback(() => {
    if (fromList) navigate(-1);
    else navigate(`${list}${search}`, { replace: true });
  }, [navigate, fromList, list, search]);
  return { href, open, close };
}

/** A moment in a recording, such as 3:07. */
export function clock(ms: number): string {
  const s = Math.max(0, Math.floor(ms / 1000));
  const h = Math.floor(s / 3600);
  const mm = Math.floor((s % 3600) / 60);
  return `${h ? `${h}:${String(mm).padStart(2, '0')}` : mm}:${String(s % 60).padStart(2, '0')}`;
}
