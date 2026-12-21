import { useState } from 'react';
import { Plus, Trash2 } from 'lucide-react';
import { api, type Survey } from '@/lib/api';
import { useProjectQuery } from '@/lib/query';
import { Button } from '@/components/ui/button';
import { Dialog, SheetBody, SheetContent, SheetFooter, SheetHeader } from '@/components/ui/dialog';
import { Field, Input, Select, Textarea } from '@/components/ui/input';
import { errorMessage } from '@/components/ui/page';
import { ToggleRow } from '@/components/settings/form';
import { hasChoices, TYPES, type Question, type QuestionType } from './shared';

type SurveyDraft = Pick<Survey, 'name' | 'description' | 'active' | 'questions' | 'targeting'>;

const newQuestion = (type: QuestionType, taken: Question[]): Question => {
  let n = taken.length + 1;
  while (taken.some((q) => q.id === `q${n}`)) n++;
  return { id: `q${n}`, type, question: '' };
};

/** Creates a survey, or edits `survey`, with the widget visitors get beside it. */
export function SurveyForm({ open, survey, onClose, onSave }: { open: boolean; survey?: Survey; onClose: () => void; onSave: (s: SurveyDraft) => Promise<void> }) {
  return (
    <Dialog open={open} onOpenChange={(o) => !o && onClose()}>
      <SheetContent className="max-w-4xl">
        <Form survey={survey} onClose={onClose} onSave={onSave} />
      </SheetContent>
    </Dialog>
  );
}

function Form({ survey, onClose, onSave }: { survey?: Survey; onClose: () => void; onSave: (s: SurveyDraft) => Promise<void> }) {
  const [name, setName] = useState(survey?.name ?? '');
  const [questions, setQuestions] = useState<Question[]>(survey?.questions?.length ? survey.questions : [newQuestion('nps', [])]);
  // Kept as typed, so that a line break at the end is not lost.
  const [choices, setChoices] = useState<Record<string, string>>(() => Object.fromEntries((survey?.questions ?? []).map((q) => [q.id, (q.choices ?? []).join('\n')])));
  const [targeting, setTargeting] = useState<Survey['targeting']>(survey?.targeting ?? {});
  const [active, setActive] = useState(survey?.active ?? true);
  const [step, setStep] = useState(0);
  const [saving, setSaving] = useState(false);
  const [error, setError] = useState('');

  const envs = useProjectQuery(['environments'], (pid) => api.listEnvironments(pid));
  const env = envs.data?.environments.find((e) => e.is_default) ?? envs.data?.environments[0];
  const flags = useProjectQuery(['flags', env?.id ?? '', ''], (pid) => api.listFlags(pid, env!.id), { enabled: Boolean(env) });
  const events = useProjectQuery(['event-names', '12m'], (pid) => api.listEventNames(pid, '12m'));
  const flag = flags.data?.flags.find((f) => f.key === targeting.flag_key);

  const setQuestion = (i: number, p: Partial<Question>) => {
    setQuestions((prev) => prev.map((q, at) => (at === i ? { ...q, ...p } : q)));
    setStep(i);
  };
  const choiceList = (q: Question) => (choices[q.id] ?? '').split('\n').map((c) => c.trim()).filter(Boolean);
  const built = questions.map((q) => ({ ...q, question: q.question.trim(), choices: hasChoices(q.type) ? choiceList(q) : undefined }));

  const submit = async (e: React.FormEvent) => {
    e.preventDefault();
    const short = built.findIndex((q) => hasChoices(q.type) && (q.choices?.length ?? 0) < 2);
    if (short >= 0) {
      setStep(short);
      return setError(`Question ${short + 1} needs at least two choices, one on each line.`);
    }
    setSaving(true);
    setError('');
    try {
      const t = Object.fromEntries(Object.entries(targeting).map(([k, v]) => [k, v?.trim()]).filter(([, v]) => v));
      await onSave({ name: name.trim(), description: survey?.description ?? '', active, questions: built, targeting: t });
    } catch (err) {
      setError(errorMessage(err));
      setSaving(false);
    }
  };

  return (
    <form onSubmit={submit} className="flex min-h-0 flex-1 flex-col">
      <SheetHeader title={survey ? 'Edit survey' : 'New survey'} description="Appears in the corner of your site. Each visitor is asked once." />
      <SheetBody className="grid content-start gap-8 md:grid-cols-[minmax(0,1fr)_320px]">
        <div className="min-w-0 space-y-6">
          <Field label="Name" hint="Only your team sees it.">
            <Input value={name} onChange={(e) => setName(e.target.value)} placeholder="Quarterly feedback" required autoFocus={!survey} />
          </Field>

          <section>
            <h3 className="mb-3 text-base">Questions</h3>
            <ol className="space-y-5">
              {questions.map((q, i) => (
                <li key={q.id} className="space-y-3 border-l-2 border-border pl-4" onFocusCapture={() => setStep(i)}>
                  <div className="flex items-center gap-2">
                    <Select aria-label={`Kind of question ${i + 1}`} value={q.type} onChange={(e) => setQuestion(i, { type: e.target.value })}>
                      {Object.entries(TYPES).map(([id, t]) => <option key={id} value={id}>{t.label}</option>)}
                    </Select>
                    {questions.length > 1 && (
                      <Button
                        type="button"
                        variant="ghost"
                        size="icon"
                        title={`Remove question ${i + 1}`}
                        onClick={() => {
                          setQuestions((prev) => prev.filter((_, at) => at !== i));
                          setStep(0);
                        }}
                      >
                        <Trash2 className="h-4 w-4" />
                      </Button>
                    )}
                  </div>
                  <Input aria-label={`Question ${i + 1}`} value={q.question} onChange={(e) => setQuestion(i, { question: e.target.value })} placeholder={TYPES[q.type as QuestionType]?.example} required />
                  {hasChoices(q.type) && (
                    <Textarea
                      aria-label={`Choices of question ${i + 1}, one on each line`}
                      rows={3}
                      value={choices[q.id] ?? ''}
                      onChange={(e) => {
                        setChoices((prev) => ({ ...prev, [q.id]: e.target.value }));
                        setStep(i);
                      }}
                      placeholder={'One choice\non each line'}
                    />
                  )}
                </li>
              ))}
            </ol>
            <Button
              type="button"
              variant="secondary"
              size="sm"
              className="mt-4"
              onClick={() => {
                setQuestions((prev) => [...prev, newQuestion('open_text', prev)]);
                setStep(questions.length);
              }}
            >
              <Plus className="h-4 w-4" /> Add question
            </Button>
          </section>

          <section className="space-y-4">
            <div>
              <h3 className="text-base">Who sees it</h3>
              <p className="mt-0.5 text-sm text-muted">Leave these empty to ask everyone, on every page.</p>
            </div>
            <Field label="Only on pages with this in the address">
              <Input value={targeting.url_contains ?? ''} onChange={(e) => setTargeting({ ...targeting, url_contains: e.target.value })} placeholder="/pricing" />
            </Field>
            <Field label="Only right after this event">
              <Input list="survey-events" value={targeting.event_name ?? ''} onChange={(e) => setTargeting({ ...targeting, event_name: e.target.value })} placeholder="checkout_completed" />
            </Field>
            <datalist id="survey-events">{(events.data?.event_names ?? []).map((n) => <option key={n} value={n} />)}</datalist>
            <div className="grid gap-4 sm:grid-cols-2">
              <Field label="Only people with this flag">
                <Select value={targeting.flag_key ?? ''} onChange={(e) => setTargeting({ ...targeting, flag_key: e.target.value, flag_variant: '' })}>
                  <option value="">Any</option>
                  {targeting.flag_key && !flag && <option value={targeting.flag_key}>{targeting.flag_key}</option>}
                  {(flags.data?.flags ?? []).filter((f) => !f.archived_at || f.key === targeting.flag_key).map((f) => <option key={f.id} value={f.key}>{f.key}</option>)}
                </Select>
              </Field>
              {targeting.flag_key && (
                <Field label="Set to">
                  <Select value={targeting.flag_variant ?? ''} onChange={(e) => setTargeting({ ...targeting, flag_variant: e.target.value })}>
                    <option value="">On</option>
                    {[...new Set([...(flag?.variants ?? []).map((v) => v.key), targeting.flag_variant].filter(Boolean))].map((v) => <option key={v} value={v}>{v}</option>)}
                  </Select>
                </Field>
              )}
            </div>
          </section>

          <ToggleRow label="Turned on" hint="Visitors see it as soon as you save." checked={active} onChange={setActive} />
        </div>

        <div className="min-w-0">
          <div className="md:sticky md:top-0">
            <div className="mb-2 flex items-center justify-between text-xs text-muted">
              <span>What visitors see</span>
              {step > 0 && <button type="button" className="link" onClick={() => setStep(0)}>Start over</button>}
            </div>
            <Preview questions={built} step={Math.min(step, built.length - 1)} onStep={setStep} fallback={name} />
          </div>
        </div>
      </SheetBody>
      <SheetFooter>
        {error && <p role="alert" className="mr-auto text-sm text-negative">{error}</p>}
        <Button type="button" variant="secondary" onClick={onClose}>Cancel</Button>
        <Button type="submit" disabled={saving}>{saving ? 'Saving…' : survey ? 'Save' : active ? 'Create and turn on' : 'Create'}</Button>
      </SheetFooter>
    </form>
  );
}

/** The widget the script draws (renderSurveyWidget in sdk.js), in its colours. */
function Preview({ questions, step, onStep, fallback }: { questions: Question[]; step: number; onStep: (i: number) => void; fallback: string }) {
  const q = questions[step];
  const last = step === questions.length - 1;
  const next = () => onStep(last ? 0 : step + 1);
  const button = 'cursor-pointer rounded-md border border-[#2a2f3a] bg-[#1b1f27] text-[12px] text-[#f3f4f6]';
  const send = <button type="button" onClick={next} className="mt-1.5 cursor-pointer rounded-md bg-[#5e6ad2] px-3 py-1.5 text-[12px] text-white">{last ? 'Send' : 'Next'}</button>;
  return (
    <div className="max-w-[320px] rounded-[10px] border border-[#2a2f3a] bg-[#111318] p-3.5 text-[#f3f4f6] shadow-card-lg">
      {questions.length > 1 && <div className="mb-1 text-[10px] text-[#9ca3af]">{step + 1} / {questions.length}</div>}
      <div className="mb-2.5 text-[13px] font-semibold [overflow-wrap:anywhere]">{q.question || TYPES[q.type as QuestionType]?.example || fallback}</div>
      {q.type === 'nps' && (
        <div className="mb-2 flex flex-wrap gap-[3px]">
          {Array.from({ length: 11 }, (_, n) => <button key={n} type="button" onClick={next} className={`${button} min-w-[22px] flex-1 rounded py-[5px] text-[11px]`}>{n}</button>)}
        </div>
      )}
      {q.type === 'rating' && (
        <div className="mb-2 flex gap-1.5">
          {[1, 2, 3, 4, 5].map((n) => <button key={n} type="button" onClick={next} className={`${button} flex-1 py-[7px]`}>{n}</button>)}
        </div>
      )}
      {q.type === 'yes_no' && ['Yes', 'No'].map((l) => <button key={l} type="button" onClick={next} className={`${button} mr-1.5 px-3 py-1.5`}>{l}</button>)}
      {q.type === 'single_choice' &&
        (q.choices?.length ? q.choices : ['First choice', 'Second choice']).map((c, i) => <button key={i} type="button" onClick={next} className={`${button} mb-[5px] block w-full px-3 py-1.5 text-left`}>{c}</button>)}
      {q.type === 'multi_choice' && (
        <>
          {(q.choices?.length ? q.choices : ['First choice', 'Second choice']).map((c, i) => (
            <label key={i} className="mb-[5px] flex cursor-pointer items-center gap-1.5 text-[12px]"><input type="checkbox" /> {c}</label>
          ))}
          {send}
        </>
      )}
      {q.type === 'open_text' && (
        <>
          <div className="mb-2 h-12 rounded-md border border-[#2a2f3a] bg-[#0a0b0e] p-1.5 text-[12px] text-[#9ca3af]">Your feedback...</div>
          {send}
        </>
      )}
      <span className="ml-2 px-2 py-1.5 text-[11px] text-[#9ca3af]">Dismiss</span>
    </div>
  );
}
