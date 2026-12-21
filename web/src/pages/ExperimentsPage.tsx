import { Link, useNavigate, useParams } from 'react-router-dom';
import { Plus } from 'lucide-react';
import { toast } from 'sonner';
import { api, type Experiment } from '@/lib/api';
import { useInvalidate, useProjectQuery } from '@/lib/query';
import { useProjectPath, useUrlState } from '@/lib/url';
import { cn } from '@/lib/utils';
import { CreateExperiment } from '@/components/experiments/CreateExperiment';
import { ExperimentDetail } from '@/components/experiments/ExperimentDetail';
import { MetricList } from '@/components/experiments/Metrics';
import { ExclusionGroups, SampleSize } from '@/components/experiments/Planning';
import { STATUS, verdict } from '@/components/experiments/shared';
import { Badge, Card } from '@/components/ui/badge';
import { Button } from '@/components/ui/button';
import { EmptyState, ErrorState, PageHeader, SkeletonRows, Tabs } from '@/components/ui/page';

type Tab = 'experiments' | 'metrics' | 'sample-size' | 'groups';

export function ExperimentsPage() {
  const { experimentId } = useParams();
  const path = useProjectPath();
  const experiments = useProjectQuery(['experiments'], (pid) => api.listExperiments(pid));
  if (experiments.isError && !experiments.data) return <Card><ErrorState error={experiments.error} onRetry={experiments.refetch} /></Card>;
  if (!experimentId) return <Home experiments={experiments.data?.experiments} />;
  if (!experiments.data) return <Card><SkeletonRows /></Card>;
  const experiment = experiments.data.experiments?.find((e) => e.id === experimentId);
  if (experiment) return <ExperimentDetail key={experiment.id} experiment={experiment} />;
  return <Card><EmptyState title="This experiment is gone" description="It may have been deleted." action={<Button asChild><Link to={path('experiments')}>See all experiments</Link></Button>} /></Card>;
}

function Home({ experiments }: { experiments?: Experiment[] }) {
  const path = useProjectPath();
  const navigate = useNavigate();
  const invalidate = useInvalidate();
  const [tab, setTab] = useUrlState<Tab>('tab', 'experiments');
  const [creating, setCreating] = useUrlState<string>('new', '');
  const add = <Button onClick={() => setCreating('1')}><Plus className="h-4 w-4" /> New experiment</Button>;

  return (
    <>
      <PageHeader title="Experiments" description="Show two versions, and see which one works better." actions={experiments?.length ? add : undefined} />
      <Tabs
        className="mb-5"
        value={tab}
        onChange={setTab}
        tabs={[
          { value: 'experiments', label: 'Experiments' },
          { value: 'metrics', label: 'Metrics' },
          { value: 'sample-size', label: 'How many people?' },
          { value: 'groups', label: 'Separate groups' },
        ]}
      />
      {tab === 'metrics' ? (
        <MetricList />
      ) : tab === 'sample-size' ? (
        <SampleSize />
      ) : tab === 'groups' ? (
        <ExclusionGroups />
      ) : (
        <Card className="overflow-hidden">
          {!experiments ? (
            <SkeletonRows rows={3} />
          ) : experiments.length === 0 ? (
            <EmptyState title="No experiments yet" description="Give half of your visitors a new version behind a feature flag, and measure whether more of them sign up." action={add} />
          ) : (
            <ul className="divide-y divide-border">{experiments.map((e) => <Row key={e.id} experiment={e} />)}</ul>
          )}
        </Card>
      )}
      <CreateExperiment
        open={creating === '1'}
        onClose={() => setCreating(null)}
        onCreated={async (e) => {
          await invalidate('experiments');
          toast.success('Experiment created. Start it when your code is ready.');
          navigate(path(`experiments/${e.id}`), { replace: true });
        }}
      />
    </>
  );
}

function Row({ experiment: e }: { experiment: Experiment }) {
  const path = useProjectPath();
  const q = useProjectQuery(['experiment-results', e.id, ''], (pid) => api.experimentResults(pid, e.id));
  const answer = q.data && verdict({ ...q.data, experiment: e });
  return (
    <li className="relative flex items-center gap-4 px-4 py-3.5 transition-colors hover:bg-surface-elevated sm:px-5">
      <div className="min-w-0 flex-1">
        <div className="flex items-center gap-2">
          <Link to={path(`experiments/${e.id}`)} className="truncate font-medium after:absolute after:inset-0">{e.name}</Link>
          <Badge variant={STATUS[e.status].tone}>{STATUS[e.status].label}</Badge>
        </div>
        <p className={cn('text-sm', answer?.tone === 'positive' ? 'text-positive' : answer?.tone === 'negative' ? 'text-negative' : 'text-muted')}>
          {answer ? answer.title : q.isError ? 'The results didn’t load' : 'Loading the results…'}
        </p>
      </div>
      {q.data && e.status !== 'draft' && (
        <div className="shrink-0 text-right">
          <div className="font-medium tabular-nums">{q.data.health.total_users.toLocaleString('en-US')}</div>
          <div className="text-xs text-muted">people, {q.data.elapsed_days} {q.data.elapsed_days === 1 ? 'day' : 'days'}</div>
        </div>
      )}
    </li>
  );
}
