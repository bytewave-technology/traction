import { useCallback } from 'react';
import { useLocation, useParams, useSearchParams } from 'react-router-dom';

/**
 * State kept in the address, so a view can be linked to and the back button
 * works. The default value is left out of it.
 */
export function useUrlState<T extends string = string>(key: string, fallback: T): [T, (v: T | null, opts?: { push?: boolean }) => void] {
  const [params, setParams] = useSearchParams();
  const value = (params.get(key) as T | null) ?? fallback;
  const set = useCallback(
    (v: T | null, opts?: { push?: boolean }) => {
      setParams(
        (prev) => {
          const next = new URLSearchParams(prev);
          if (v === null || v === fallback || v === '') next.delete(key);
          else next.set(key, v);
          return next;
        },
        { replace: !opts?.push }
      );
    },
    [key, fallback, setParams]
  );
  return [value, set];
}

/** Builds paths inside the current project: path('flags') -> /app/prj_…/flags. */
export function useProjectPath(): (page?: string) => string {
  const { projectId } = useParams();
  const { search } = useLocation();
  const range = new URLSearchParams(search).get('range');
  return useCallback(
    (page = '') => {
      const base = `/app/${projectId}${page ? `/${page}` : ''}`;
      if (!range || base.includes('range=')) return base;
      return `${base}${base.includes('?') ? '&' : '?'}range=${range}`;
    },
    [projectId, range]
  );
}
