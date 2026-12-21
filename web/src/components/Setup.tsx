import { useEffect, useState } from 'react';
import { useNavigate } from 'react-router-dom';
import { Check } from 'lucide-react';
import { toast } from 'sonner';
import { api } from '@/lib/api';
import { eventLabel } from '@/lib/activity';
import { INSTALL_METHODS, installSteps, serverOrigin, type InstallMethod } from '@/lib/install';
import { useInvalidate, useProjectQuery } from '@/lib/query';
import { useProjectPath } from '@/lib/url';
import { useApp } from '@/context/AppContext';
import { CodeBlock } from '@/components/CodeBlock';
import { Button } from '@/components/ui/button';
import { EmptyState, errorMessage, PageHeader, Tabs } from '@/components/ui/page';

/** Connects an app to the project, and shows its first event arriving. */
export function Setup() {
  const { currentProject, currentOrg, allProjects, refreshProjects, selectProject } = useApp();
  const [method, setMethod] = useState<InstallMethod>('html');
  const [adding, setAdding] = useState(false);
  const invalidate = useInvalidate();
  const navigate = useNavigate();
  const path = useProjectPath();

  const events = useProjectQuery(['first-event'], (pid) => api.listEvents(pid, { range: '30d', limit: 1 }), { refetchInterval: 2000 });
  const latest = events.data?.events[0];
  const latestName = latest?.event_name;
  // The setup list in the sidebar ticks off what just arrived.
  useEffect(() => {
    if (latestName) invalidate('event-names');
  }, [latestName]);

  if (!currentProject) return null;
  if (currentProject.is_demo) {
    return <EmptyState title="The sample project takes no events" description="Switch to a project of your own to connect an app." />;
  }
  const sample = allProjects.find((p) => p.is_demo && p.organization_id === currentOrg?.id);
  const canAdmin = currentOrg?.role === 'owner' || currentOrg?.role === 'admin';

  const openSample = async () => {
    if (sample) return selectProject(sample.id);
    if (!currentOrg) return;
    setAdding(true);
    try {
      const { project } = await api.createDemoProject(currentOrg.id);
      await refreshProjects();
      navigate(`/app/${project.id}`);
    } catch (e) {
      toast.error(errorMessage(e));
    } finally {
      setAdding(false);
    }
  };

  return (
    <div className="mx-auto max-w-3xl">
      <PageHeader title={`Connect ${currentProject.name}`} description="Add the code to your app and open it. The first event shows up here by itself." />
      <Tabs label="Where the events come from" value={method} onChange={setMethod} tabs={INSTALL_METHODS} />
      <div className="mt-5 space-y-5">
        {installSteps(method, serverOrigin(), currentProject.public_write_key, currentProject.secret_api_key || undefined).map((s) => (
          <div key={s.text}>
            <p className="mb-2.5 text-sm">{s.text}</p>
            <CodeBlock code={s.code} file={s.file} wrap={method === 'agent'} />
          </div>
        ))}
      </div>

      <div aria-live="polite" className="mt-6 flex min-h-[72px] flex-wrap items-center gap-x-4 gap-y-3 rounded-xl border border-border bg-surface px-5 py-4">
        {latest ? (
          <>
            <span className="flex h-7 w-7 shrink-0 items-center justify-center rounded-full bg-positive/12 text-positive"><Check className="h-4 w-4" /></span>
            <div className="min-w-0 flex-1">
              <div className="font-medium">It works</div>
              <div className="truncate text-xs text-muted">
                {eventLabel(latest.event_name)} arrived{latest.pathname && <> from <code>{latest.pathname}</code></>}
                {latest.browser && `, sent by ${latest.browser}`}.
              </div>
            </div>
            <Button
              onClick={() => {
                invalidate();
                navigate(path());
              }}
            >
              Open the overview
            </Button>
          </>
        ) : (
          <>
            <span className="relative mx-2 flex h-3 w-3 shrink-0" aria-hidden="true">
              <span className="absolute inset-0 animate-ping rounded-full bg-primary/50" />
              <span className="relative h-3 w-3 rounded-full bg-primary" />
            </span>
            <div className="min-w-0 flex-1">
              <div className="font-medium">Waiting for the first event</div>
              <div className="text-xs text-muted">Nothing after a minute? Check the browser console, and that an ad blocker isn’t stopping <code>/sdk.js</code>.</div>
            </div>
          </>
        )}
      </div>

      {!latest && (sample || canAdmin) && (
        <p className="mt-6 text-sm text-muted">
          Not ready to add code?{' '}
          <button type="button" className="link" onClick={openSample} disabled={adding}>
            {adding ? 'Filling the sample project…' : 'Explore a sample project'}
          </button>{' '}
          with two months of made-up data.
        </p>
      )}
    </div>
  );
}
