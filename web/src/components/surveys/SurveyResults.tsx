import { useMemo, useState } from 'react';
import { Link } from 'react-router-dom';
import type { api, Survey } from '@/lib/api';
import { usePeople } from '@/lib/activity';
import { useProjectPath } from '@/lib/url';
import { cn, formatDateTime, formatRelativeTime, plural } from '@/lib/utils';
import { Who } from '@/components/Who';
import { BarList } from '@/components/charts/BarList';
import { Badge, Card } from '@/components/ui/badge';
import { Button } from '@/components/ui/button';
import { Select } from '@/components/ui/input';
import type { Question } from './shared';

export type SurveyResponse = Awaited<ReturnType<typeof api.listSurveyResponses>>['responses'][number];

type Group = 'high' | 'middle' | 'low';
const GROUPS: Record<Group, { nps: string; rating: string; color: string }> = {
  high: { nps: 'Would recommend (9–10)', rating: 'Happy (4–5)', color: 'bg-positive' },
  middle: { nps: 'Neutral (7–8)', rating: 'Neutral (3)', color: 'bg-border-strong' },
  low: { nps: 'Would not (0–6)', rating: 'Unhappy (1–2)', color: 'bg-negative' },
};

/** A score's number, or null when the question was left without one. */
const score = (v: unknown) => (v === '' || v === null || v === undefined || !Number.isFinite(Number(v)) ? null : Number(v));
const groupOf = (type: string, n: number): Group => (type === 'nps' ? (n >= 9 ? 'high' : n >= 7 ? 'middle' : 'low') : n >= 4 ? 'high' : n >= 3 ? 'middle' : 'low');
const share = (n: number, of: number) => `${of ? Math.round((n / of) * 100) : 0}%`;

export function SurveyResults({ survey, responses }: { survey: Survey; responses: SurveyResponse[] }) {
  const scored = survey.questions.find((q) => q.type === 'nps' || q.type === 'rating');
  return (
    <div className="space-y-5">
      {survey.questions.map((q, i) => (
        <Card key={q.id} className="p-5">
          <h2 className="text-base [overflow-wrap:anywhere]">{q.question || `Question ${i + 1}`}</h2>
          {q.type === 'nps' || q.type === 'rating' ? (
            <Scores question={q} responses={responses} />
          ) : q.type === 'open_text' ? (
            <Texts question={q} scored={scored} responses={responses} />
          ) : (
            <Choices question={q} responses={responses} />
          )}
        </Card>
      ))}
    </div>
  );
}

function Scores({ question, responses }: { question: Question; responses: SurveyResponse[] }) {
  const nps = question.type === 'nps';
  const values = responses.map((r) => score(r.answers?.[question.id])).filter((n): n is number => n !== null);
  if (values.length === 0) return <NoAnswers />;
  const scale = nps ? Array.from({ length: 11 }, (_, n) => n) : [1, 2, 3, 4, 5];
  const counts = scale.map((n) => values.filter((v) => v === n).length);
  const max = Math.max(1, ...counts);
  const groups = { high: 0, middle: 0, low: 0 };
  values.forEach((v) => groups[groupOf(question.type, v)]++);
  const average = values.reduce((a, b) => a + b, 0) / values.length;
  const net = Math.round(((groups.high - groups.low) / values.length) * 100);

  return (
    <div className="mt-4 grid gap-x-10 gap-y-6 md:grid-cols-[15rem_minmax(0,1fr)]">
      <div>
        <div className="flex items-baseline gap-2">
          <span className="text-2xl font-semibold tabular-nums">{nps ? (net > 0 ? `+${net}` : net) : average.toFixed(1)}</span>
          <span className="text-sm text-muted">{nps ? 'NPS, from −100 to 100' : 'out of 5'}</span>
        </div>
        <p className="mt-1 text-xs text-muted">
          {nps
            ? `${share(groups.high, values.length)} would recommend minus ${share(groups.low, values.length)} who would not. ${plural(values.length, 'answer')}, ${average.toFixed(1)} on average.`
            : `The average of ${plural(values.length, 'answer')}.`}
        </p>
        <ul className="mt-4 space-y-1.5 text-xs">
          {(Object.keys(GROUPS) as Group[]).map((g) => (
            <li key={g} className="flex items-center gap-2">
              <span aria-hidden="true" className={cn('h-2.5 w-2.5 rounded-sm', GROUPS[g].color)} />
              <span className="flex-1">{GROUPS[g][nps ? 'nps' : 'rating']}</span>
              <span className="tabular-nums text-muted">{groups[g]}</span>
              <span className="w-9 text-right font-medium tabular-nums">{share(groups[g], values.length)}</span>
            </li>
          ))}
        </ul>
      </div>
      <ol aria-label="Answers for each score" className="flex h-44 items-stretch gap-1 sm:gap-1.5">
        {scale.map((n, i) => (
          <li key={n} aria-label={`${n}: ${plural(counts[i], 'answer')}`} className="flex min-w-0 flex-1 flex-col items-center gap-1 text-xs tabular-nums">
            <div className="flex w-full flex-1 flex-col items-center justify-end">
              {counts[i] > 0 && <span className="mb-1 text-muted">{counts[i]}</span>}
              <div className={cn('w-full max-w-12 rounded-t', counts[i] ? GROUPS[groupOf(question.type, n)].color : 'bg-border')} style={{ height: `${(counts[i] / max) * 78}%`, minHeight: 2 }} />
            </div>
            <span>{n}</span>
          </li>
        ))}
      </ol>
    </div>
  );
}

function Choices({ question, responses }: { question: Question; responses: SurveyResponse[] }) {
  const answers = responses.map((r) => r.answers?.[question.id]).filter((a) => (Array.isArray(a) ? a.length > 0 : a !== undefined && a !== null && a !== ''));
  if (answers.length === 0) return <NoAnswers />;
  const counts = new Map<string, number>((question.type === 'yes_no' ? ['Yes', 'No'] : (question.choices ?? [])).map((c) => [c, 0]));
  answers.flatMap((a) => (Array.isArray(a) ? a : [a])).forEach((a) => counts.set(String(a), (counts.get(String(a)) ?? 0) + 1));
  const items = [...counts].map(([key, value]) => ({ key, label: key, title: key, value, note: share(value, answers.length) }));
  if (question.type !== 'yes_no') items.sort((a, b) => b.value - a.value);
  return (
    <>
      <p className="mb-3 mt-1 text-xs text-muted">
        {plural(answers.length, 'answer')}
        {question.type === 'multi_choice' && '. People could pick several, so the shares can add up to more than 100%.'}
      </p>
      <BarList items={items} />
    </>
  );
}

const PAGE = 20;

function Texts({ question, scored, responses }: { question: Question; scored?: Question; responses: SurveyResponse[] }) {
  const path = useProjectPath();
  const [group, setGroup] = useState<'' | Group>('');
  const [shown, setShown] = useState(PAGE);
  const written = useMemo(
    () =>
      responses
        .map((r) => ({ r, text: String(r.answers?.[question.id] ?? '').trim(), score: scored ? score(r.answers?.[scored.id]) : null }))
        .filter((a) => a.text),
    [responses, question.id, scored]
  );
  const list = written.filter((a) => !group || (scored && a.score !== null && groupOf(scored.type, a.score) === group));
  const people = usePeople(list.slice(0, shown).map((a) => a.r.distinct_id));
  if (written.length === 0) return <NoAnswers />;

  return (
    <>
      <div className="mt-1 flex flex-wrap items-center justify-between gap-3">
        <p className="text-xs text-muted">{plural(written.length, 'written answer')}</p>
        {scored && (
          <Select aria-label="Show answers from" value={group} onChange={(e) => { setGroup(e.target.value as '' | Group); setShown(PAGE); }} className="w-auto">
            <option value="">From everyone</option>
            {(Object.keys(GROUPS) as Group[]).map((g) => <option key={g} value={g}>{GROUPS[g][scored.type === 'nps' ? 'nps' : 'rating']}</option>)}
          </Select>
        )}
      </div>
      {list.length === 0 ? (
        <p className="py-6 text-sm text-muted">Nobody in this group wrote anything.</p>
      ) : (
        <ul className="mt-2 divide-y divide-border">
          {list.slice(0, shown).map(({ r, text, score: n }) => (
            <li key={r.id} className="py-3">
              <p className="whitespace-pre-wrap text-sm [overflow-wrap:anywhere]">{text}</p>
              <div className="mt-1.5 flex flex-wrap items-center gap-x-2.5 gap-y-1 text-xs text-muted">
                {n !== null && scored && (
                  <Badge variant={{ high: 'positive', middle: 'default', low: 'negative' }[groupOf(scored.type, n)] as 'positive' | 'default' | 'negative'}>
                    {n} of {scored.type === 'nps' ? 10 : 5}
                  </Badge>
                )}
                {people.get(r.distinct_id) ? (
                  <Link to={path(`persons/${people.get(r.distinct_id)!.id}`)} className="hover:text-foreground hover:underline"><Who person={people.get(r.distinct_id)} distinctId={r.distinct_id} /></Link>
                ) : (
                  <Who distinctId={r.distinct_id} />
                )}
                <time dateTime={r.created_at} title={formatDateTime(r.created_at)}>{formatRelativeTime(r.created_at)}</time>
                {r.url && <span className="min-w-0 truncate" title={r.url}>{r.url.replace(/^https?:\/\//, '')}</span>}
              </div>
            </li>
          ))}
        </ul>
      )}
      {list.length > shown && (
        <Button variant="secondary" size="sm" className="mt-2" onClick={() => setShown(shown + PAGE)}>Show {Math.min(PAGE, list.length - shown)} more</Button>
      )}
    </>
  );
}

const NoAnswers = () => <p className="mt-2 text-sm text-muted">Nobody has answered this yet.</p>;
