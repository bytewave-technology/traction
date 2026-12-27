import { useEffect, useState } from 'react';
import { Navigate, NavLink, useNavigate, useParams, useSearchParams } from 'react-router-dom';
import { toast } from 'sonner';
import { api } from '@/lib/api';
import { useProjectPath } from '@/lib/url';
import { cn, formatDate } from '@/lib/utils';
import { useApp } from '@/context/AppContext';
import { ReverseProxySettings } from '@/components/ReverseProxySettings';
import { AgentSettings } from '@/components/settings/AgentSettings';
import { AlertSettings } from '@/components/settings/AlertSettings';
import { SectionHead, SettingsForm, useDraft } from '@/components/settings/form';
import { KeySettings } from '@/components/settings/KeySettings';
import { MaintenanceSettings, MemberSettings, PlanSettings } from '@/components/settings/OrgSettings';
import { CalendarSettings, DataSettings, FilterSettings, ReplaySettings } from '@/components/settings/QuerySettings';
import { Card } from '@/components/ui/badge';
import { Button } from '@/components/ui/button';
import { CopyButton } from '@/components/ui/copy-button';
import { Dialog, DialogContent, DialogDescription, DialogHeader, DialogTitle } from '@/components/ui/dialog';
import { Field, Input, Select } from '@/components/ui/input';
import { errorMessage, PageHeader } from '@/components/ui/page';

const SECTIONS = {
  project: { label: 'General', render: ProjectSettings },
  keys: { label: 'Keys and install', render: KeySettings },
  data: { label: 'Data and privacy', render: DataSettings },
  replay: { label: 'Session replay', render: ReplaySettings },
  filters: { label: 'Test accounts and pages', render: FilterSettings },
  alerts: { label: 'Alerts', render: AlertSettings },
  agents: { label: 'AI agents', render: AgentSettings },
  members: { label: 'Members', render: MemberSettings },
  proxy: { label: 'Ad blockers', render: ReverseProxySettings },
  plan: { label: 'Plan and usage', render: PlanSettings },
  maintenance: { label: 'Backup and cleanup', render: MaintenanceSettings },
};
type Section = keyof typeof SECTIONS;
const PROJECT: Section[] = ['project', 'keys', 'data', 'replay', 'filters', 'alerts'];
const ORGANIZATION: Section[] = ['members', 'agents', 'proxy', 'plan', 'maintenance'];

/** The ?tab= of old links, which Stripe still comes back to. */
const OLD_TABS: Record<string, Section> = { projects: 'project', proxy: 'proxy', team: 'members', billing: 'plan' };

export function SettingsPage() {
  const { section = 'project' } = useParams();
  const [params] = useSearchParams();
  const { currentOrg } = useApp();
  const navigate = useNavigate();
  const path = useProjectPath();

  const old = OLD_TABS[params.get('tab') ?? ''];
  const checkout = params.get('checkout');
  useEffect(() => {
    if (checkout === 'success') toast.success('Payment received. The new plan starts in a moment.', { id: 'checkout' });
    if (checkout === 'cancelled') toast('Payment cancelled. Nothing was charged.', { id: 'checkout' });
  }, [checkout]);
  if (old) return <Navigate to={path(`settings/${old}`)} replace />;
  if (!(section in SECTIONS)) return <Navigate to={path('settings')} replace />;

  const Body = SECTIONS[section as Section].render;
  const groups = [
    { label: 'Project', items: PROJECT },
    { label: currentOrg?.name ?? 'Organization', items: ORGANIZATION },
  ];
  const to = (s: Section) => path(s === 'project' ? 'settings' : `settings/${s}`);

  return (
    <>
      <PageHeader title="Settings" />
      <div className="gap-10 md:flex">
        <nav aria-label="Settings" className="hidden w-52 shrink-0 md:block">
          {groups.map((g) => (
            <div key={g.label} className="mb-5">
              <div className="truncate px-2.5 pb-1 text-2xs text-subtle">{g.label}</div>
              {g.items.map((s) => (
                <NavLink
                  key={s}
                  to={to(s)}
                  end
                  className={({ isActive }) =>
                    cn('flex h-8 items-center rounded-lg px-2.5 text-sm transition-colors', isActive ? 'bg-secondary font-medium' : 'text-muted hover:text-foreground')
                  }
                >
                  {SECTIONS[s].label}
                </NavLink>
              ))}
            </div>
          ))}
        </nav>
        <Select aria-label="Section" value={section} onChange={(e) => navigate(to(e.target.value as Section))} className="mb-5 h-10 md:hidden">
          {groups.map((g) => (
            <optgroup key={g.label} label={g.label}>
              {g.items.map((s) => <option key={s} value={s}>{SECTIONS[s].label}</option>)}
            </optgroup>
          ))}
        </Select>
        <div className="min-w-0 max-w-3xl flex-1">
          <Body key={section} />
        </div>
      </div>
    </>
  );
}

function ProjectSettings() {
  const { currentProject, currentOrg, refreshProjects } = useApp();
  const { draft, dirty, set, reset } = useDraft({ name: currentProject?.name ?? '' });
  const [deleting, setDeleting] = useState(false);
  if (!currentProject) return null;

  return (
    <div className="space-y-5">
      <SettingsForm
        title="General"
        dirty={dirty && draft.name.trim() !== ''}
        onDiscard={reset}
        onSave={async () => {
          await api.updateProject(currentProject.id, { name: draft.name.trim() });
          await refreshProjects();
          reset();
        }}
      >
        <Field label="Project name">
          <Input value={draft.name} onChange={(e) => set({ name: e.target.value })} required />
        </Field>
        <div className="text-sm">
          <div className="mb-1 text-xs font-medium">Project id</div>
          <div className="flex items-center gap-1">
            <code className="[overflow-wrap:anywhere]">{currentProject.id}</code>
            <CopyButton text={currentProject.id} label="Copy project id" />
          </div>
          <p className="mt-1 text-xs text-muted">Created {formatDate(currentProject.created_at)}</p>
        </div>
      </SettingsForm>

      <CalendarSettings />

      {currentOrg?.role === 'owner' && (
        <Card>
          <SectionHead
            title="Delete this project"
            description="Deletes its events, people, replays, flags, experiments and dashboards for good. Flags stop being served to your app."
            action={<Button variant="destructive" size="sm" onClick={() => setDeleting(true)}>Delete project</Button>}
          />
        </Card>
      )}
      <Dialog open={deleting} onOpenChange={setDeleting}>
        <DialogContent className="max-w-md">
          <DeleteProject onCancel={() => setDeleting(false)} />
        </DialogContent>
      </Dialog>
    </div>
  );
}

function DeleteProject({ onCancel }: { onCancel: () => void }) {
  const { currentProject, projects, allProjects, refreshProjects } = useApp();
  const navigate = useNavigate();
  const [typed, setTyped] = useState('');
  const [busy, setBusy] = useState(false);
  if (!currentProject) return null;
  const { id, name } = currentProject;
  return (
    <form
      onSubmit={async (e) => {
        e.preventDefault();
        setBusy(true);
        try {
          await api.deleteProject(id);
          toast.success(`${name} was deleted`);
          // Leave before the project disappears from the list under this page.
          const next = [...projects, ...allProjects].find((p) => p.id !== id);
          if (next) navigate(`/app/${next.id}`, { replace: true });
          await refreshProjects();
          if (!next) navigate('/app', { replace: true });
        } catch (err) {
          toast.error(errorMessage(err));
          setBusy(false);
        }
      }}
    >
      <DialogHeader>
        <DialogTitle>Delete {name}?</DialogTitle>
        <DialogDescription>Everything in it is deleted for good. This can’t be undone.</DialogDescription>
      </DialogHeader>
      <Field label={<>Type <strong>{name}</strong> to confirm</>}>
        <Input value={typed} onChange={(e) => setTyped(e.target.value)} autoComplete="off" autoFocus />
      </Field>
      <div className="mt-6 flex justify-end gap-2">
        <Button type="button" variant="secondary" onClick={onCancel}>Cancel</Button>
        <Button type="submit" variant="danger" disabled={typed.trim() !== name || busy}>{busy ? 'Deleting…' : 'Delete project'}</Button>
      </div>
    </form>
  );
}
