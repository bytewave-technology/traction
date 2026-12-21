import { QueryClient, useQuery, type UseQueryResult } from '@tanstack/react-query';
import { useApp } from '@/context/AppContext';

export const queryClient = new QueryClient({
  defaultOptions: {
    queries: {
      staleTime: 20_000,
      retry: (count, err) => count < 1 && !((err as { status?: number })?.status ?? 0),
      refetchOnWindowFocus: false,
    },
  },
});

/**
 * Loads something of the current project. The result is cached under the
 * project and `key`, and what was on screen stays there while a new key loads:
 *
 *   const flags = useProjectQuery(['flags', envId], (pid) => api.listFlags(pid, envId));
 */
export function useProjectQuery<T>(
  key: readonly unknown[],
  load: (projectId: string) => Promise<T>,
  opts: { enabled?: boolean; refetchInterval?: number | false; keepPrevious?: boolean } = {}
): UseQueryResult<T> {
  const { currentProject } = useApp();
  const pid = currentProject?.id ?? '';
  return useQuery<T>({
    queryKey: ['project', pid, ...key],
    queryFn: () => load(pid),
    enabled: Boolean(pid) && opts.enabled !== false,
    refetchInterval: opts.refetchInterval,
    placeholderData:
      opts.keepPrevious === false
        ? undefined
        : (previous, query) => (query?.queryKey[1] === pid ? previous : undefined),
  });
}

/** Reloads what is cached under the current project and `key` after a change. */
export function useInvalidate() {
  const { currentProject } = useApp();
  return (...key: unknown[]) =>
    queryClient.invalidateQueries({ queryKey: ['project', currentProject?.id ?? '', ...key] });
}
