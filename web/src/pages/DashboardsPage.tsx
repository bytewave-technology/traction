import { useState } from 'react';
import { Link, useNavigate, useParams } from 'react-router-dom';
import { ArrowDown, ArrowUp, MoreHorizontal, Pencil, Pin, Plus, RefreshCw, StretchHorizontal, Trash2, Type } from 'lucide-react';
import { toast } from 'sonner';
import { api, type Dashboard, type Insight } from '@/lib/api';
import { useInvalidate, useProjectQuery } from '@/lib/query';
import { useProjectPath, useUrlState } from '@/lib/url';
import { cn, formatDate, plural } from '@/lib/utils';
import { RANGES, RANGE_LABELS, useApp } from '@/context/AppContext';
import { insightPage, KIND_NAMES } from '@/components/insights/config';
import { InsightView } from '@/components/insights/InsightView';
import { TimeZoneButton } from '@/components/TimeZone';
import { Card } from '@/components/ui/badge';
import { Button } from '@/components/ui/button';
import { useConfirm } from '@/components/ui/confirm';
import { Dialog, DialogContent, DialogDescription, DialogHeader, DialogTitle } from '@/components/ui/dialog';
import { Field, Input, Select } from '@/components/ui/input';
import { DropdownMenu, DropdownMenuContent, DropdownMenuItem, DropdownMenuSeparator, DropdownMenuTrigger } from '@/components/ui/menu';
import { EmptyState, errorMessage, ErrorState, PageHeader, SkeletonRows } from '@/components/ui/page';

const useCanEdit = () => useApp().currentOrg?.role !== 'viewer';

export function DashboardsPage() {
  const { currentProject } = useApp();
  const canEdit = useCanEdit();
  const path = useProjectPath();
  const navigate = useNavigate();
  const invalidate = useInvalidate();
  const [creating, setCreating] = useState(false);
  const list = useProjectQuery(['dashboards'], (pid) => api.listDashboards(pid));
  const insights = useProjectQuery(['insights'], (pid) => api.listInsights(pid));
  const dashboards = [...(list.data?.dashboards ?? [])].sort((a, b) => Number(b.pinned) - Number(a.pinned));
  const count = (id: string) => insights.data?.insights.filter((i) => i.dashboard_id === id).length;

  return (
    <>
      <PageHeader
        title="Dashboards"
        description="The numbers you look at often, on one page."
        actions={canEdit && dashboards.length > 0 && <Button onClick={() => setCreating(true)}><Plus className="h-4 w-4" /> New dashboard</Button>}
      />
      <Card>
        {list.isError ? (
          <ErrorState error={list.error} onRetry={() => list.refetch()} />
        ) : !list.data ? (
          <SkeletonRows rows={3} />
        ) : dashboards.length === 0 ? (
          <EmptyState
            title="Make your first dashboard"
            description="Ask a question in Insights, such as how many people sign up each day, and save the answer here. It is worked out again each time you open it."
            action={
              <>
                {canEdit && <Button onClick={() => setCreating(true)}>New dashboard</Button>}
                <Button variant="secondary" asChild><Link to={path('insights')}>Open Insights</Link></Button>
              </>
            }
          />
        ) : (
          <ul>
            {dashboards.map((d) => {
              const n = count(d.id);
              return (
                <li key={d.id} className="border-b border-border last:border-0">
                  <Link to={path(`dashboards/${d.id}`)} className="flex items-center gap-4 px-4 py-3.5 transition-colors hover:bg-surface-elevated sm:px-5">
                    <div className="min-w-0 flex-1">
                      <div className="flex items-center gap-1.5 font-medium">
                        <span className="truncate">{d.name}</span>
                        {d.pinned && <Pin className="h-3.5 w-3.5 shrink-0 text-subtle" aria-label="Pinned" />}
                      </div>
                      {d.description && <div className="truncate text-sm text-muted">{d.description}</div>}
                    </div>
                    <div className="shrink-0 text-right text-xs text-muted">
                      {n !== undefined && <div className="tabular-nums">{plural(n, 'insight')}</div>}
                      <div>Made {formatDate(d.created_at)}</div>
                    </div>
                  </Link>
                </li>
              );
            })}
          </ul>
        )}
      </Card>
      <DetailsDialog
        open={creating}
        onClose={() => setCreating(false)}
        title="New dashboard"
        action="Create dashboard"
        onSave={async (name, description) => {
          const { dashboard } = await api.createDashboard(currentProject!.id, name, description);
          invalidate('dashboards');
          navigate(path(`dashboards/${dashboard.id}`));
        }}
      />
    </>
  );
}

export function DashboardPage() {
  const { dashboardId = '' } = useParams();
  const { currentProject } = useApp();
  const canEdit = useCanEdit();
  const path = useProjectPath();
  const navigate = useNavigate();
  const confirm = useConfirm();
  const invalidate = useInvalidate();
  // Not `range`: that one follows people from page to page, and would replace
  // the dates each insight was saved with.
  const [dates, setDates] = useUrlState<string>('dates', '');
  const [editing, setEditing] = useState(false);
  const [refreshing, setRefreshing] = useState(false);
  const query = useProjectQuery(['dashboard', dashboardId], (pid) => api.getDashboard(pid, dashboardId), { keepPrevious: false });

  if (query.isError) {
    return <Card><ErrorState error={query.error} onRetry={() => query.refetch()} /></Card>;
  }
  const dashboard = query.data?.dashboard;
  if (!dashboard || !currentProject) return <Card><SkeletonRows /></Card>;
  const insights = [...(dashboard.insights ?? [])].sort((a, b) => a.sort_order - b.sort_order);
  const pid = currentProject.id;

  const change = async (work: Promise<unknown>, done?: string) => {
    try {
      await work;
      if (done) toast.success(done);
    } catch (e) {
      toast.error(errorMessage(e));
    }
    invalidate('dashboards');
    invalidate('insights');
    return invalidate('dashboard', dashboardId);
  };

  const move = (from: number, to: number) => {
    const order = [...insights];
    order.splice(to, 0, ...order.splice(from, 1));
    return change(Promise.all(order.map((i, at) => i.sort_order !== at && api.updateInsight(pid, i.id, { sort_order: at }))));
  };

  const remove = async (d: Dashboard) => {
    const ok = await confirm({
      title: `Delete ${d.name}?`,
      description: insights.length ? `Its ${plural(insights.length, 'insight')} will be deleted too. This can’t be undone.` : 'This can’t be undone.',
      action: 'Delete dashboard',
    });
    if (!ok) return;
    try {
      await api.deleteDashboard(pid, d.id);
      toast.success(`Deleted ${d.name}`);
      navigate(path('dashboards'));
    } catch (e) {
      toast.error(errorMessage(e));
      invalidate('dashboard', dashboardId);
    }
    invalidate('dashboards');
    invalidate('insights');
  };

  return (
    <>
      <Link to={path('dashboards')} className="mb-1.5 inline-block text-sm text-muted hover:text-foreground">Dashboards</Link>
      <PageHeader
        title={dashboard.name}
        description={dashboard.description}
        actions={
          <>
            <TimeZoneButton />
            <Select aria-label="Dates" value={dates} onChange={(e) => setDates(e.target.value)} className="w-52">
              <option value="">Dates of each insight</option>
              {RANGES.map((r) => <option key={r} value={r}>{RANGE_LABELS[r]}</option>)}
              <option value="mtd">This month</option>
              <option value="ytd">This year</option>
            </Select>
            <Button
              variant="secondary"
              size="icon"
              className="h-9 w-9"
              title="Refresh"
              onClick={async () => {
                setRefreshing(true);
                await invalidate('insight-result');
                setRefreshing(false);
              }}
            >
              <RefreshCw className={cn('h-4 w-4', refreshing && 'animate-spin')} />
            </Button>
            {canEdit && (
              <>
                <Button asChild><Link to={path('insights')}><Plus className="h-4 w-4" /> Add insight</Link></Button>
                <DropdownMenu>
                  <DropdownMenuTrigger asChild>
                    <Button variant="secondary" size="icon" className="h-9 w-9" title="Dashboard menu"><MoreHorizontal className="h-4 w-4" /></Button>
                  </DropdownMenuTrigger>
                  <DropdownMenuContent>
                    <DropdownMenuItem onSelect={() => setEditing(true)}><Pencil /> Rename</DropdownMenuItem>
                    <DropdownMenuItem onSelect={() => change(api.updateDashboard(pid, dashboard.id, { pinned: !dashboard.pinned }))}>
                      <Pin /> {dashboard.pinned ? 'Unpin' : 'Pin to the top of the list'}
                    </DropdownMenuItem>
                    <DropdownMenuSeparator />
                    <DropdownMenuItem destructive onSelect={() => remove(dashboard)}><Trash2 /> Delete dashboard</DropdownMenuItem>
                  </DropdownMenuContent>
                </DropdownMenu>
              </>
            )}
          </>
        }
      />
      {insights.length === 0 ? (
        <Card>
          <EmptyState
            title="Nothing on this dashboard yet"
            description="Make a trend, funnel or any other insight, then choose Save to dashboard."
            action={<Button asChild><Link to={path('insights')}>Open Insights</Link></Button>}
          />
        </Card>
      ) : (
        <div className="grid gap-4 lg:grid-cols-2">
          {insights.map((insight, i) => (
            <Tile
              key={insight.id}
              insight={insight}
              dates={dates}
              canEdit={canEdit}
              onChange={change}
              onEarlier={i > 0 ? () => move(i, i - 1) : undefined}
              onLater={i < insights.length - 1 ? () => move(i, i + 1) : undefined}
            />
          ))}
        </div>
      )}
      <DetailsDialog
        open={editing}
        onClose={() => setEditing(false)}
        title="Rename dashboard"
        action="Save"
        initial={dashboard}
        onSave={async (name, description) => {
          await api.updateDashboard(pid, dashboard.id, { name, description });
          invalidate('dashboards');
          await invalidate('dashboard', dashboardId);
        }}
      />
    </>
  );
}

function Tile({
  insight,
  dates,
  canEdit,
  onChange,
  onEarlier,
  onLater,
}: {
  insight: Insight;
  dates: string;
  canEdit: boolean;
  onChange: (work: Promise<unknown>, done?: string) => Promise<unknown>;
  onEarlier?: () => void;
  onLater?: () => void;
}) {
  const { currentProject } = useApp();
  const path = useProjectPath();
  const confirm = useConfirm();
  const [renaming, setRenaming] = useState(false);
  const pid = currentProject?.id ?? '';
  const result = useProjectQuery(['insight-result', insight.id, dates], (p) => api.insightResult(p, insight.id, dates));
  const wide = insight.col_span === 2;
  const page = path(insightPage(insight, dates));

  return (
    <Card className={cn(wide && 'lg:col-span-2')}>
      <div className="flex items-center gap-2 pl-4 pr-2 pt-3 sm:pl-5">
        <h2 className="min-w-0 flex-1 truncate text-base">
          <Link to={page} className="hover:text-accent" title={`Open in Insights (${KIND_NAMES[insight.kind]})`}>{insight.name}</Link>
        </h2>
        <DropdownMenu>
          <DropdownMenuTrigger asChild>
            <Button variant="ghost" size="icon" title={`Menu of ${insight.name}`}><MoreHorizontal className="h-4 w-4" /></Button>
          </DropdownMenuTrigger>
          <DropdownMenuContent>
            <DropdownMenuItem asChild><Link to={page}><Pencil /> {canEdit ? 'Edit' : 'Open'} in Insights</Link></DropdownMenuItem>
            {canEdit && (
              <>
                <DropdownMenuItem onSelect={() => setRenaming(true)}><Type /> Rename</DropdownMenuItem>
                <DropdownMenuItem className="hidden lg:flex" onSelect={() => onChange(api.updateInsight(pid, insight.id, { col_span: wide ? 1 : 2 }))}>
                  <StretchHorizontal /> {wide ? 'Make half width' : 'Make full width'}
                </DropdownMenuItem>
                {onEarlier && <DropdownMenuItem onSelect={onEarlier}><ArrowUp /> Move earlier</DropdownMenuItem>}
                {onLater && <DropdownMenuItem onSelect={onLater}><ArrowDown /> Move later</DropdownMenuItem>}
                <DropdownMenuSeparator />
                <DropdownMenuItem
                  destructive
                  onSelect={async () => {
                    if (await confirm({ title: `Delete ${insight.name}?`, description: 'It leaves this dashboard. The events it counts stay.', action: 'Delete insight' })) {
                      onChange(api.deleteInsight(pid, insight.id), `Deleted ${insight.name}`);
                    }
                  }}
                >
                  <Trash2 /> Delete
                </DropdownMenuItem>
              </>
            )}
          </DropdownMenuContent>
        </DropdownMenu>
      </div>
      <div className="px-4 pb-4 pt-2 sm:px-5 sm:pb-5">
        {result.isError ? (
          <ErrorState className="py-6" error={result.error} onRetry={() => result.refetch()} />
        ) : !result.data ? (
          <SkeletonRows rows={5} className="px-0 py-3" />
        ) : (
          <div className={cn('transition-opacity', result.isPlaceholderData && 'opacity-50')}>
            <InsightView kind={insight.kind} result={result.data.result} config={insight.query_config} />
          </div>
        )}
      </div>
      <DetailsDialog
        open={renaming}
        onClose={() => setRenaming(false)}
        title="Rename insight"
        action="Save"
        initial={insight}
        nameOnly
        onSave={async (name) => {
          await api.updateInsight(pid, insight.id, { name });
          await onChange(Promise.resolve());
        }}
      />
    </Card>
  );
}

interface Details {
  name: string;
  description: string;
}

function DetailsDialog({
  open,
  onClose,
  title,
  ...form
}: {
  open: boolean;
  onClose: () => void;
  title: string;
  action: string;
  initial?: Details;
  nameOnly?: boolean;
  onSave: (name: string, description: string) => Promise<void>;
}) {
  return (
    <Dialog open={open} onOpenChange={(o) => !o && onClose()}>
      <DialogContent className="max-w-md">
        <DialogHeader>
          <DialogTitle>{title}</DialogTitle>
          {!form.initial && <DialogDescription>Give it a name now. You add insights to it from Insights.</DialogDescription>}
        </DialogHeader>
        <DetailsForm {...form} onClose={onClose} />
      </DialogContent>
    </Dialog>
  );
}

function DetailsForm({
  action,
  initial,
  nameOnly,
  onSave,
  onClose,
}: {
  action: string;
  initial?: Details;
  nameOnly?: boolean;
  onSave: (name: string, description: string) => Promise<void>;
  onClose: () => void;
}) {
  const [name, setName] = useState(initial?.name ?? '');
  const [description, setDescription] = useState(initial?.description ?? '');
  const [saving, setSaving] = useState(false);
  const [error, setError] = useState('');
  return (
    <form
      className="space-y-4"
      onSubmit={async (e) => {
        e.preventDefault();
        setSaving(true);
        setError('');
        try {
          await onSave(name.trim(), description.trim());
          onClose();
        } catch (err) {
          setError(errorMessage(err));
          setSaving(false);
        }
      }}
    >
      <Field label="Name" error={error}><Input value={name} onChange={(e) => setName(e.target.value)} required autoFocus /></Field>
      {!nameOnly && <Field label="Description" hint="Optional"><Input value={description} onChange={(e) => setDescription(e.target.value)} /></Field>}
      <div className="flex justify-end gap-2 pt-1">
        <Button type="button" variant="secondary" onClick={onClose}>Cancel</Button>
        <Button type="submit" disabled={saving || !name.trim()}>{action}</Button>
      </div>
    </form>
  );
}
