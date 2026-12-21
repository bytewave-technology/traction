import { Link, useParams, useSearchParams } from 'react-router-dom';
import { Plus, Search } from 'lucide-react';
import { api, type Environment } from '@/lib/api';
import { useProjectQuery } from '@/lib/query';
import { useProjectPath, useUrlState } from '@/lib/url';
import { formatRelativeTime } from '@/lib/utils';
import { formatNumber } from '@/lib/utils';
import { CreateFlag } from '@/components/flags/CreateFlag';
import { FlagDetail } from '@/components/flags/FlagDetail';
import { Segments } from '@/components/flags/Segments';
import { describeServing, EnvironmentPicker, useEnvironment, useToggleFlag } from '@/components/flags/shared';
import { Badge, Card } from '@/components/ui/badge';
import { Button } from '@/components/ui/button';
import { Input } from '@/components/ui/input';
import { EmptyState, ErrorState, PageHeader, SkeletonRows, Tabs } from '@/components/ui/page';
import { Switch } from '@/components/ui/switch';

export function FlagsPage() {
  const { flagKey } = useParams();
  return flagKey ? <FlagDetail key={flagKey} flagKey={flagKey} /> : <FlagList />;
}

function FlagList() {
  const { env, envs, setEnv } = useEnvironment();
  const [tab, setTab] = useUrlState<'flags' | 'segments'>('tab', 'flags');
  const [params, setParams] = useSearchParams();
  const creating = params.has('new');
  const setCreating = (on: boolean) =>
    setParams((prev) => {
      const next = new URLSearchParams(prev);
      if (on) next.set('new', '1');
      else next.delete('new');
      return next;
    }, { replace: true });

  return (
    <>
      <PageHeader
        title="Feature flags"
        description="Turn features on for some people, without a new release."
        actions={
          <>
            {tab === 'flags' && <EnvironmentPicker env={env} envs={envs} onChange={setEnv} />}
            <Button onClick={() => setCreating(true)}><Plus className="h-4 w-4" /> New flag</Button>
          </>
        }
      />
      <Tabs className="mb-5" value={tab} onChange={setTab} tabs={[{ value: 'flags', label: 'Flags' }, { value: 'segments', label: 'Segments' }]} />
      {tab === 'segments' ? <Segments /> : <FlagTable env={env} onCreate={() => setCreating(true)} />}
      <CreateFlag open={creating} onClose={() => setCreating(false)} env={env} />
    </>
  );
}

function FlagTable({ env, onCreate }: { env?: Environment; onCreate: () => void }) {
  const [q, setQ] = useUrlState<string>('q', '');
  const [archived, setArchived] = useUrlState<string>('archived', '');
  const path = useProjectPath();
  const toggle = useToggleFlag(env);
  const flags = useProjectQuery(['flags', env?.id ?? '', archived], (pid) => api.listFlags(pid, env!.id, archived === '1'), { enabled: Boolean(env) });

  if (flags.isError) return <Card><ErrorState error={flags.error} onRetry={flags.refetch} /></Card>;
  if (!flags.data) return <Card><SkeletonRows /></Card>;
  const all = flags.data.flags.filter((f) => (archived === '1' ? f.archived_at : !f.archived_at));
  if (all.length === 0 && archived !== '1') {
    return (
      <Card>
        <EmptyState
          title="No flags yet"
          description="Put a new feature behind a flag, show it to 10% of people, and turn it off in a second if something goes wrong."
          action={<Button onClick={onCreate}><Plus className="h-4 w-4" /> New flag</Button>}
        />
        <p className="pb-6 text-center text-xs"><button type="button" className="link" onClick={() => setArchived('1')}>See archived flags</button></p>
      </Card>
    );
  }
  const list = all.filter((f) => `${f.key} ${f.name} ${f.description}`.toLowerCase().includes(q.toLowerCase()));

  return (
    <>
      <div className="mb-3 flex items-center gap-3">
        <div className="relative w-full max-w-xs">
          <Search className="pointer-events-none absolute left-3 top-2.5 h-4 w-4 text-subtle" />
          <Input data-search value={q} onChange={(e) => setQ(e.target.value)} placeholder="Search flags" aria-label="Search flags" className="pl-9" />
        </div>
        <button type="button" className="ml-auto text-xs text-muted hover:text-foreground" onClick={() => setArchived(archived === '1' ? null : '1')}>
          {archived === '1' ? 'Back to active flags' : 'Archived'}
        </button>
      </div>
      <Card className="overflow-hidden">
        {list.length === 0 ? (
          <EmptyState title={q ? `No flag matches “${q}”` : 'No archived flags'} />
        ) : (
          <ul className="divide-y divide-border">
            {list.map((f) => (
              <li key={f.id} className="relative flex items-center gap-4 px-4 py-3.5 transition-colors hover:bg-surface-elevated sm:px-5">
                <Switch
                  className="z-10"
                  checked={Boolean(f.config?.enabled)}
                  disabled={!f.config || Boolean(f.archived_at)}
                  onCheckedChange={(on) => void toggle(f, on)}
                  aria-label={`${f.key} in ${env?.name}`}
                />
                <div className="min-w-0 flex-1">
                  <div className="flex items-center gap-2">
                    <Link to={path(`flags/${encodeURIComponent(f.key)}${env ? `?env=${env.key}` : ''}`)} className="truncate font-medium after:absolute after:inset-0">
                      {f.key}
                    </Link>
                    {f.is_kill_switch && <Badge>Kill switch</Badge>}
                    {f.is_stale && !f.archived_at && <Badge variant="warning" title="It has served everyone or nobody for over 30 days">Ready to remove</Badge>}
                  </div>
                  <p className="truncate text-xs text-muted">{f.description || (f.name !== f.key ? f.name : describeServing(f))}</p>
                </div>
                <div className="hidden w-64 shrink-0 truncate text-sm md:block">{describeServing(f)}</div>
                <div className="hidden w-32 shrink-0 text-right text-xs text-muted lg:block" title="How often it was asked for in the last 7 days">
                  {f.eval_count_7d > 0 ? `${formatNumber(f.eval_count_7d)} uses this week` : f.last_eval_at ? `Used ${formatRelativeTime(f.last_eval_at)}` : 'Not used yet'}
                </div>
              </li>
            ))}
          </ul>
        )}
      </Card>
    </>
  );
}
