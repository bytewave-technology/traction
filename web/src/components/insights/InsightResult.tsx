import { useState } from 'react';
import { Link, useNavigate, useSearchParams } from 'react-router-dom';
import type { UseQueryResult } from '@tanstack/react-query';
import { toast } from 'sonner';
import { api, type InsightKind } from '@/lib/api';
import { useInvalidate, useProjectQuery } from '@/lib/query';
import { useProjectPath } from '@/lib/url';
import { cn } from '@/lib/utils';
import { useApp } from '@/context/AppContext';
import { Card } from '@/components/ui/badge';
import { Button } from '@/components/ui/button';
import { errorMessage, ErrorState, SkeletonRows } from '@/components/ui/page';
import { SaveInsight } from './SaveInsight';

/** The answer to the form above it: what is on screen can be saved. */
export function InsightResult<T>({
  kind,
  title,
  query,
  config,
  hint,
  actions,
  children,
}: {
  kind: InsightKind;
  title: string;
  query: UseQueryResult<T>;
  /** What a dashboard would keep. */
  config: Record<string, unknown>;
  /** Said instead of a result while the form is not filled in. */
  hint?: string;
  actions?: React.ReactNode;
  children: (data: T) => React.ReactNode;
}) {
  const { currentOrg, currentProject } = useApp();
  const canSave = currentOrg?.role !== 'viewer';
  const [params] = useSearchParams();
  const editId = params.get('edit');
  const dashboardId = params.get('dashboard') ?? '';
  const editing = useProjectQuery(['dashboard', dashboardId], (pid) => api.getDashboard(pid, dashboardId), { enabled: Boolean(editId && dashboardId) });
  const insight = editId ? editing.data?.dashboard.insights?.find((i) => i.id === editId) : undefined;

  const path = useProjectPath();
  const navigate = useNavigate();
  const invalidate = useInvalidate();
  const [saving, setSaving] = useState(false);

  const saveChanges = async () => {
    if (!currentProject || !insight) return;
    setSaving(true);
    try {
      await api.updateInsight(currentProject.id, insight.id, { kind, query_config: config });
      invalidate('dashboard', dashboardId);
      invalidate('insight-result', insight.id);
      toast.success(`Saved ${insight.name}`);
      navigate(path(`dashboards/${dashboardId}`));
    } catch (e) {
      toast.error(errorMessage(e));
      setSaving(false);
    }
  };

  return (
    <Card className="mt-4">
      <div className="flex flex-wrap items-center justify-between gap-x-4 gap-y-2.5 border-b border-border px-4 py-3 sm:px-5">
        <div className="min-w-0">
          <h2 className="truncate text-base" title={title}>{insight?.name ?? title}</h2>
          {insight && (
            <p className="text-xs text-muted">
              Editing a tile of <Link className="link" to={path(`dashboards/${dashboardId}`)}>{editing.data?.dashboard.name}</Link>
            </p>
          )}
        </div>
        <div className="flex flex-wrap items-center gap-2">
          {actions}
          {canSave && <SaveInsight kind={kind} config={config} defaultName={insight?.name ?? title} disabled={Boolean(hint)} secondary={Boolean(insight)} />}
          {canSave && insight && <Button onClick={saveChanges} disabled={saving || Boolean(hint)}>Save changes</Button>}
        </div>
      </div>
      <div className="p-4 sm:p-5" aria-busy={query.isFetching}>
        {hint ? (
          <p className="py-12 text-center text-sm text-muted">{hint}</p>
        ) : query.isError ? (
          <ErrorState error={query.error} onRetry={() => query.refetch()} />
        ) : query.data === undefined ? (
          <SkeletonRows className="p-0" />
        ) : (
          <div className={cn('transition-opacity', query.isPlaceholderData && 'opacity-50')}>{children(query.data)}</div>
        )}
      </div>
    </Card>
  );
}
