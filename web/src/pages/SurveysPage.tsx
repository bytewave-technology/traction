import { useState } from 'react';
import { Link, useNavigate, useParams } from 'react-router-dom';
import { ArrowLeft, Download, MoreHorizontal, Plus, Trash2 } from 'lucide-react';
import { toast } from 'sonner';
import { api, type Survey } from '@/lib/api';
import { useInvalidate, useProjectQuery } from '@/lib/query';
import { useProjectPath, useUrlState } from '@/lib/url';
import { downloadFile, formatNumber, plural, toCSV } from '@/lib/utils';
import { useApp } from '@/context/AppContext';
import { SurveyForm } from '@/components/surveys/SurveyForm';
import { SurveyResults } from '@/components/surveys/SurveyResults';
import { describeAudience } from '@/components/surveys/shared';
import { Card } from '@/components/ui/badge';
import { Button } from '@/components/ui/button';
import { useConfirm } from '@/components/ui/confirm';
import { DropdownMenu, DropdownMenuContent, DropdownMenuItem, DropdownMenuTrigger } from '@/components/ui/menu';
import { EmptyState, ErrorState, errorMessage, PageHeader, SkeletonRows } from '@/components/ui/page';
import { Switch } from '@/components/ui/switch';

/** The server sends no more than this many answers at once. */
const LATEST = 200;

export function SurveysPage() {
  const { surveyId } = useParams();
  const surveys = useProjectQuery(['surveys'], (pid) => api.listSurveys(pid));
  if (surveys.isError && !surveys.data) return <Card><ErrorState error={surveys.error} onRetry={surveys.refetch} /></Card>;
  if (!surveyId) return <SurveyList surveys={surveys.data?.surveys} />;
  if (!surveys.data) return <Card><SkeletonRows /></Card>;
  const survey = surveys.data.surveys?.find((s) => s.id === surveyId);
  return survey ? <SurveyDetail key={survey.id} survey={survey} /> : <Missing />;
}

function Missing() {
  const path = useProjectPath();
  return <Card><EmptyState title="This survey is gone" description="It may have been deleted." action={<Button asChild><Link to={path('surveys')}>See all surveys</Link></Button>} /></Card>;
}

function useToggleSurvey() {
  const { currentProject } = useApp();
  const invalidate = useInvalidate();
  const set = async (s: Survey, active: boolean): Promise<void> => {
    const { name, description, questions, targeting } = s;
    try {
      await api.updateSurvey(currentProject!.id, s.id, { name, description, questions, targeting, active });
      await invalidate('surveys');
      toast.success(active ? 'Survey is on. Visitors can see it now.' : 'Survey is off. Its answers are kept.', { action: { label: 'Undo', onClick: () => void set(s, !active) } });
    } catch (e) {
      toast.error(errorMessage(e));
    }
  };
  return set;
}

function SurveyList({ surveys }: { surveys?: Survey[] }) {
  const { currentProject } = useApp();
  const path = useProjectPath();
  const navigate = useNavigate();
  const invalidate = useInvalidate();
  const toggle = useToggleSurvey();
  const [creating, setCreating] = useUrlState<string>('new', '');
  const add = <Button onClick={() => setCreating('1')}><Plus className="h-4 w-4" /> New survey</Button>;

  return (
    <>
      <PageHeader title="Surveys" description="Ask visitors a question while they use your site." actions={surveys?.length ? add : undefined} />
      <Card className="overflow-hidden">
        {!surveys ? (
          <SkeletonRows rows={3} />
        ) : surveys.length === 0 ? (
          <EmptyState title="No surveys yet" description="Ask how likely people are to recommend you, or why they are leaving a page, and read the answers here." action={add} />
        ) : (
          <ul className="divide-y divide-border">
            {surveys.map((s) => (
              <li key={s.id} className="relative flex items-center gap-4 px-4 py-3.5 transition-colors hover:bg-surface-elevated sm:px-5">
                <Switch className="z-10" checked={s.active} onCheckedChange={(on) => void toggle(s, on)} aria-label={`${s.name} is on`} />
                <div className="min-w-0 flex-1">
                  <Link to={path(`surveys/${s.id}`)} className="block truncate font-medium after:absolute after:inset-0">{s.name}</Link>
                  <p className="truncate text-xs text-muted">{describeAudience(s.targeting)}</p>
                </div>
                <div className="shrink-0 text-right">
                  <div className="font-medium tabular-nums">{formatNumber(s.response_count)}</div>
                  <div className="text-xs text-muted">{s.response_count === 1 ? 'response' : 'responses'}</div>
                </div>
              </li>
            ))}
          </ul>
        )}
      </Card>
      <SurveyForm
        open={creating === '1'}
        onClose={() => setCreating(null)}
        onSave={async (draft) => {
          const { survey } = await api.createSurvey(currentProject!.id, draft);
          await invalidate('surveys');
          toast.success(draft.active ? 'Survey created. Visitors can see it now.' : 'Survey created. Turn it on when it is ready.');
          navigate(path(`surveys/${survey.id}`), { replace: true });
        }}
      />
    </>
  );
}

function SurveyDetail({ survey }: { survey: Survey }) {
  const { currentProject } = useApp();
  const path = useProjectPath();
  const navigate = useNavigate();
  const confirm = useConfirm();
  const invalidate = useInvalidate();
  const toggle = useToggleSurvey();
  const [editing, setEditing] = useState(false);
  const q = useProjectQuery(['survey-responses', survey.id], (pid) => api.listSurveyResponses(pid, survey.id, LATEST), { keepPrevious: false });
  const responses = q.data?.responses ?? [];

  const remove = async () => {
    const ok = await confirm({
      title: `Delete “${survey.name}”?`,
      description: `${survey.response_count ? `Its ${plural(survey.response_count, 'response')} will be deleted too. ` : ''}This can’t be undone.`,
      action: 'Delete survey',
    });
    if (!ok) return;
    try {
      await api.deleteSurvey(currentProject!.id, survey.id);
      navigate(path('surveys'), { replace: true });
      await invalidate('surveys');
      toast.success('Survey deleted');
    } catch (e) {
      toast.error(errorMessage(e));
    }
  };

  const download = () =>
    downloadFile(
      `${survey.name.replace(/[^\w-]+/g, '-').toLowerCase()}.csv`,
      toCSV(
        ['Date', 'Person', 'Page', ...survey.questions.map((x) => x.question)],
        responses.map((r) => [
          r.created_at,
          r.distinct_id,
          r.url,
          ...survey.questions.map((x) => {
            const a = r.answers?.[x.id];
            return Array.isArray(a) ? a.join(', ') : a;
          }),
        ])
      ),
      'text/csv'
    );

  return (
    <>
      <Link to={path('surveys')} className="mb-3 inline-flex items-center gap-1.5 text-sm text-muted hover:text-foreground">
        <ArrowLeft className="h-4 w-4" /> Surveys
      </Link>
      <PageHeader
        title={survey.name}
        description={`${describeAudience(survey.targeting)}. ${plural(survey.response_count, 'response')}.`}
        actions={
          <>
            <label className="mr-1 flex cursor-pointer items-center gap-2 text-sm">
              <Switch checked={survey.active} onCheckedChange={(on) => void toggle(survey, on)} />
              {survey.active ? 'On' : 'Off'}
            </label>
            <Button variant="secondary" onClick={() => setEditing(true)}>Edit</Button>
            <DropdownMenu>
              <DropdownMenuTrigger asChild><Button variant="ghost" size="icon" title="More"><MoreHorizontal className="h-4 w-4" /></Button></DropdownMenuTrigger>
              <DropdownMenuContent>
                <DropdownMenuItem disabled={responses.length === 0} onSelect={download}><Download /> Download answers (CSV)</DropdownMenuItem>
                <DropdownMenuItem destructive onSelect={() => void remove()}><Trash2 /> Delete survey</DropdownMenuItem>
              </DropdownMenuContent>
            </DropdownMenu>
          </>
        }
      />
      {q.isError && !q.data ? (
        <Card><ErrorState error={q.error} onRetry={q.refetch} /></Card>
      ) : !q.data ? (
        <Card><SkeletonRows /></Card>
      ) : responses.length === 0 ? (
        <Card>
          <EmptyState
            title="No responses yet"
            description={survey.active ? 'Answers appear here as visitors send them. Each visitor is asked once.' : 'The survey is off, so nobody sees it.'}
            action={survey.active ? undefined : <Button onClick={() => void toggle(survey, true)}>Turn on</Button>}
          />
        </Card>
      ) : (
        <>
          {survey.response_count > responses.length && <p className="mb-3 text-xs text-muted">Showing the latest {responses.length} of {plural(survey.response_count, 'response')}.</p>}
          <SurveyResults survey={survey} responses={responses} />
        </>
      )}
      <SurveyForm
        open={editing}
        survey={survey}
        onClose={() => setEditing(false)}
        onSave={async (draft) => {
          await api.updateSurvey(currentProject!.id, survey.id, draft);
          await invalidate('surveys');
          setEditing(false);
          toast.success('Survey saved');
        }}
      />
    </>
  );
}
