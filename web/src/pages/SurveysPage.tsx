import { useCallback, useEffect, useMemo, useState } from 'react';
import { BarChart3, Bell, MessageSquare, Plus, Send, Trash2 } from 'lucide-react';
import { api, type Survey, type Webhook } from '@/lib/api';
import { useApp } from '@/context/AppContext';
import { Button } from '@/components/ui/button';
import { Input } from '@/components/ui/input';
import { Switch } from '@/components/ui/switch';
import { Badge, Card } from '@/components/ui/badge';
import { Dialog, DialogContent, DialogHeader, DialogTitle } from '@/components/ui/dialog';

interface DraftQuestion {
  id: string;
  type: 'nps' | 'rating' | 'yes_no' | 'single_choice' | 'multi_choice' | 'open_text';
  question: string;
  choicesText: string;
}

interface SurveyRespRow {
  id: string;
  distinct_id: string;
  answers: Record<string, unknown>;
  active_flags: Record<string, unknown>;
  url: string;
  created_at: string;
}

const selectCls = 'h-8 rounded border border-border bg-surface px-2 text-xs';

export function SurveysPage() {
  const { currentProject } = useApp();
  const [tab, setTab] = useState<'surveys' | 'webhooks'>('surveys');
  const [surveys, setSurveys] = useState<Survey[]>([]);
  const [webhooks, setWebhooks] = useState<Webhook[]>([]);

  const [svName, setSvName] = useState('');
  const [questions, setQuestions] = useState<DraftQuestion[]>([
    { id: 'q1', type: 'nps', question: 'How likely are you to recommend this feature?', choicesText: '' },
  ]);
  const [svFlag, setSvFlag] = useState('');
  const [svURL, setSvURL] = useState('');
  const [svEvent, setSvEvent] = useState('');

  // Responses dialog state
  const [viewingSurvey, setViewingSurvey] = useState<Survey | null>(null);
  const [responses, setResponses] = useState<SurveyRespRow[]>([]);
  const [loadingResponses, setLoadingResponses] = useState(false);

  const [whName, setWhName] = useState('');
  const [whURL, setWhURL] = useState('');
  const [whFmt, setWhFmt] = useState<Webhook['format']>('slack');
  const [whEvents, setWhEvents] = useState('flag.updated,experiment.guardrail,error.created');

  const load = useCallback(async () => {
    if (!currentProject) return;
    const [sRes, wRes] = await Promise.all([api.listSurveys(currentProject.id), api.listWebhooks(currentProject.id)]);
    setSurveys(sRes.surveys || []);
    setWebhooks(wRes.webhooks || []);
  }, [currentProject]);

  useEffect(() => {
    load();
  }, [load]);

  const updateQuestion = (idx: number, patch: Partial<DraftQuestion>) => {
    setQuestions((prev) => prev.map((q, i) => (i === idx ? { ...q, ...patch } : q)));
  };

  const addQuestion = () => {
    setQuestions((prev) => [
      ...prev,
      { id: `q${prev.length + 1}`, type: 'open_text', question: '', choicesText: '' },
    ]);
  };

  const removeQuestion = (idx: number) => {
    if (questions.length <= 1) return;
    setQuestions((prev) => prev.filter((_, i) => i !== idx));
  };

  const openResponses = async (sv: Survey) => {
    if (!currentProject) return;
    setViewingSurvey(sv);
    setResponses([]);
    setLoadingResponses(true);
    try {
      const res = await api.listSurveyResponses(currentProject.id, sv.id);
      setResponses(res.responses || []);
    } finally {
      setLoadingResponses(false);
    }
  };

  const toggleSurveyActive = async (sv: Survey, active: boolean) => {
    if (!currentProject) return;
    await api.updateSurvey(currentProject.id, sv.id, {
      name: sv.name,
      description: sv.description,
      active,
      questions: sv.questions,
      targeting: sv.targeting,
    });
    load();
  };

  const npsSummary = useMemo(() => {
    if (!viewingSurvey) return null;
    const npsQ = viewingSurvey.questions.find((q) => q.type === 'nps');
    if (!npsQ) return null;
    const scores: number[] = [];
    for (const r of responses) {
      const val = Number(r.answers?.[npsQ.id]);
      if (!Number.isNaN(val) && val >= 0 && val <= 10) scores.push(val);
    }
    if (scores.length === 0) return null;
    const promoters = scores.filter((s) => s >= 9).length;
    const detractors = scores.filter((s) => s <= 6).length;
    const avg = scores.reduce((a, b) => a + b, 0) / scores.length;
    const pctPromoters = (promoters / scores.length) * 100;
    const pctDetractors = (detractors / scores.length) * 100;
    return {
      question: npsQ.question,
      count: scores.length,
      avg,
      pctPromoters,
      pctDetractors,
      score: pctPromoters - pctDetractors,
    };
  }, [viewingSurvey, responses]);

  if (!currentProject) return null;

  return (
    <div className="space-y-5">
      <div>
        <h1 className="text-xl font-normal tracking-tight text-foreground">Surveys &amp; Alerts</h1>
        <p className="mt-0.5 text-xs text-muted">
          Multi-question in-app surveys targeted by feature flags, URL, or event, plus Slack/Discord/HMAC webhooks.
        </p>
      </div>

      <div className="seg-group">
        <button
          type="button"
          onClick={() => setTab('surveys')}
          className={`seg-pill ${tab === 'surveys' ? 'seg-pill-active' : 'seg-pill-idle'}`}
        >
          <MessageSquare className="h-3.5 w-3.5" /> Surveys ({surveys.length})
        </button>
        <button
          type="button"
          onClick={() => setTab('webhooks')}
          className={`seg-pill ${tab === 'webhooks' ? 'seg-pill-active' : 'seg-pill-idle'}`}
        >
          <Bell className="h-3.5 w-3.5" /> Webhooks &amp; Alerts ({webhooks.length})
        </button>
      </div>

      {tab === 'surveys' && (
        <div className="grid gap-4 lg:grid-cols-2">
          <Card className="p-4 space-y-3">
            <div className="flex items-center justify-between">
              <h2 className="text-xs font-semibold text-foreground">Create In-App Survey</h2>
              <Button variant="ghost" size="sm" onClick={addQuestion} className="h-7 px-2 text-xs">
                <Plus className="h-3 w-3" /> Add Question
              </Button>
            </div>
            <Input value={svName} onChange={(e) => setSvName(e.target.value)} placeholder="Beta Feedback Survey" />

            <div className="space-y-2">
              {questions.map((q, idx) => (
                <div key={idx} className="rounded border border-border bg-background p-2.5 space-y-2">
                  <div className="flex items-center gap-2">
                    <span className="font-mono text-[10px] text-subtle">Q{idx + 1}</span>
                    <select
                      value={q.type}
                      onChange={(e) => updateQuestion(idx, { type: e.target.value as DraftQuestion['type'] })}
                      className={`${selectCls} flex-1`}
                    >
                      <option value="nps">NPS (0–10)</option>
                      <option value="rating">Rating (1–5)</option>
                      <option value="yes_no">Yes / No</option>
                      <option value="single_choice">Single choice</option>
                      <option value="multi_choice">Multiple choice</option>
                      <option value="open_text">Open text</option>
                    </select>
                    {questions.length > 1 && (
                      <Button variant="ghost" size="icon" className="h-7 w-7" onClick={() => removeQuestion(idx)}>
                        <Trash2 className="h-3 w-3 text-muted hover:text-negative" />
                      </Button>
                    )}
                  </div>
                  <Input
                    value={q.question}
                    onChange={(e) => updateQuestion(idx, { question: e.target.value })}
                    placeholder="Question text"
                    className="h-8 text-xs"
                  />
                  {(q.type === 'single_choice' || q.type === 'multi_choice') && (
                    <Input
                      value={q.choicesText}
                      onChange={(e) => updateQuestion(idx, { choicesText: e.target.value })}
                      placeholder="Choices (comma-separated, e.g. Fast, Reliable, Simple)"
                      className="h-8 text-xs"
                    />
                  )}
                </div>
              ))}
            </div>

            <div className="grid gap-2 sm:grid-cols-3">
              <Input value={svFlag} onChange={(e) => setSvFlag(e.target.value)} placeholder="Flag key (opt)" className="h-8 font-mono text-xs" />
              <Input value={svURL} onChange={(e) => setSvURL(e.target.value)} placeholder="URL contains (opt)" className="h-8 font-mono text-xs" />
              <Input value={svEvent} onChange={(e) => setSvEvent(e.target.value)} placeholder="Event name (opt)" className="h-8 font-mono text-xs" />
            </div>

            <Button
              size="sm"
              onClick={async () => {
                if (!svName.trim()) return;
                const built = questions
                  .filter((q) => q.question.trim())
                  .map((q, idx) => ({
                    id: `q${idx + 1}`,
                    type: q.type,
                    question: q.question.trim(),
                    choices:
                      q.type === 'single_choice' || q.type === 'multi_choice'
                        ? q.choicesText.split(',').map((c) => c.trim()).filter(Boolean)
                        : undefined,
                  }));
                if (built.length === 0) return;
                await api.createSurvey(currentProject.id, {
                  name: svName.trim(),
                  active: true,
                  questions: built,
                  targeting: {
                    flag_key: svFlag.trim() || undefined,
                    url_contains: svURL.trim() || undefined,
                    event_name: svEvent.trim() || undefined,
                  },
                });
                setSvName('');
                setSvFlag('');
                setSvURL('');
                setSvEvent('');
                setQuestions([{ id: 'q1', type: 'nps', question: 'How likely are you to recommend this feature?', choicesText: '' }]);
                load();
              }}
            >
              <Plus className="h-3.5 w-3.5" /> Create Survey
            </Button>
          </Card>

          <Card className="p-4 space-y-2">
            {surveys.length === 0 ? (
              <p className="py-8 text-center text-xs text-subtle">No surveys created yet.</p>
            ) : (
              surveys.map((sv) => (
                <div key={sv.id} className="flex items-center justify-between gap-2 rounded border border-border bg-background p-3 text-xs">
                  <div className="min-w-0">
                    <div className="flex flex-wrap items-center gap-2">
                      <span className="font-medium text-foreground">{sv.name}</span>
                      <Badge variant={sv.active ? 'positive' : 'default'}>{sv.active ? 'active' : 'paused'}</Badge>
                      <span className="font-mono text-[10px] text-subtle">{sv.questions.length}q</span>
                    </div>
                    <p className="mt-0.5 text-[11px] text-muted">
                      {sv.response_count} responses
                      {sv.targeting?.flag_key ? ` · flag:${sv.targeting.flag_key}` : ''}
                      {sv.targeting?.event_name ? ` · event:${sv.targeting.event_name}` : ''}
                      {sv.targeting?.url_contains ? ` · url:${sv.targeting.url_contains}` : ''}
                    </p>
                  </div>
                  <div className="flex items-center gap-2 shrink-0">
                    <Switch checked={sv.active} onCheckedChange={(v) => toggleSurveyActive(sv, v)} />
                    <Button variant="secondary" size="sm" onClick={() => openResponses(sv)}>
                      <BarChart3 className="h-3 w-3" /> Responses
                    </Button>
                    <Button variant="ghost" size="icon" onClick={async () => { await api.deleteSurvey(currentProject.id, sv.id); load(); }}>
                      <Trash2 className="h-3.5 w-3.5" />
                    </Button>
                  </div>
                </div>
              ))
            )}
          </Card>
        </div>
      )}

      {tab === 'webhooks' && (
        <div className="grid gap-4 lg:grid-cols-2">
          <Card className="p-4 space-y-2.5">
            <h2 className="text-xs font-semibold text-foreground">Add Webhook / Alert Channel</h2>
            <Input value={whName} onChange={(e) => setWhName(e.target.value)} placeholder="Ops Alerts" />
            <Input value={whURL} onChange={(e) => setWhURL(e.target.value)} placeholder="https://hooks.slack.com/..." className="font-mono" />
            <select value={whFmt} onChange={(e) => setWhFmt(e.target.value as Webhook['format'])} className="h-8 w-full rounded border border-border bg-surface px-2 text-xs">
              <option value="slack">Slack</option>
              <option value="discord">Discord</option>
              <option value="json">Generic JSON (HMAC-SHA256)</option>
            </select>
            <Input value={whEvents} onChange={(e) => setWhEvents(e.target.value)} placeholder="flag.updated,error.created,experiment.guardrail" className="font-mono" />
            <Button
              size="sm"
              onClick={async () => {
                if (!whURL.trim()) return;
                await api.createWebhook(currentProject.id, {
                  name: whName.trim() || whFmt,
                  url: whURL.trim(),
                  format: whFmt,
                  events: whEvents.split(',').map((s) => s.trim()).filter(Boolean),
                  enabled: true,
                });
                setWhName('');
                setWhURL('');
                load();
              }}
            >
              <Plus className="h-3.5 w-3.5" /> Save Webhook
            </Button>
          </Card>

          <Card className="p-4 space-y-2">
            {webhooks.map((w) => (
              <div key={w.id} className="flex items-center justify-between rounded border border-border bg-background p-3 text-xs">
                <div className="min-w-0 pr-2">
                  <div className="flex items-center gap-2">
                    <span className="font-medium text-foreground">{w.name}</span>
                    <Badge>{w.format}</Badge>
                    {w.last_status > 0 && <Badge variant={w.last_status < 400 ? 'positive' : 'negative'}>HTTP {w.last_status}</Badge>}
                  </div>
                  <p className="truncate font-mono text-[10px] text-subtle">{w.url}</p>
                </div>
                <div className="flex items-center gap-1 shrink-0">
                  <Button variant="secondary" size="sm" onClick={async () => { await api.testWebhook(currentProject.id, w.id); load(); }}>
                    <Send className="h-3 w-3" /> Test
                  </Button>
                  <Button variant="ghost" size="icon" onClick={async () => { await api.deleteWebhook(currentProject.id, w.id); load(); }}>
                    <Trash2 className="h-3.5 w-3.5" />
                  </Button>
                </div>
              </div>
            ))}
          </Card>
        </div>
      )}

      <Dialog open={Boolean(viewingSurvey)} onOpenChange={(o) => !o && setViewingSurvey(null)}>
        <DialogContent className="max-w-2xl max-h-[85vh] overflow-y-auto">
          {viewingSurvey && (
            <>
              <DialogHeader>
                <DialogTitle className="text-sm">{viewingSurvey.name} — Responses ({responses.length})</DialogTitle>
              </DialogHeader>
              <div className="space-y-4 text-xs">
                {npsSummary && (
                  <Card className="grid grid-cols-2 gap-3 p-3 sm:grid-cols-4">
                    <div>
                      <div className="text-[10px] uppercase text-subtle">NPS Score</div>
                      <div className="font-mono text-lg font-semibold text-primary tabular-nums">
                        {npsSummary.score.toFixed(0)}
                      </div>
                    </div>
                    <div>
                      <div className="text-[10px] uppercase text-subtle">Average</div>
                      <div className="font-mono text-lg font-semibold text-foreground tabular-nums">
                        {npsSummary.avg.toFixed(1)}
                      </div>
                    </div>
                    <div>
                      <div className="text-[10px] uppercase text-subtle">Promoters (9–10)</div>
                      <div className="font-mono text-lg font-semibold text-positive tabular-nums">
                        {npsSummary.pctPromoters.toFixed(0)}%
                      </div>
                    </div>
                    <div>
                      <div className="text-[10px] uppercase text-subtle">Detractors (0–6)</div>
                      <div className="font-mono text-lg font-semibold text-negative tabular-nums">
                        {npsSummary.pctDetractors.toFixed(0)}%
                      </div>
                    </div>
                  </Card>
                )}

                {loadingResponses ? (
                  <p className="py-6 text-center text-muted">Loading responses…</p>
                ) : responses.length === 0 ? (
                  <p className="py-6 text-center text-subtle">No responses submitted yet.</p>
                ) : (
                  <div className="space-y-2">
                    {responses.map((resp) => (
                      <div key={resp.id} className="rounded border border-border bg-background p-3 space-y-1.5">
                        <div className="flex flex-wrap justify-between gap-2 font-mono text-[10px] text-subtle">
                          <span>{resp.distinct_id || 'anon'} · {resp.url || '—'}</span>
                          <span>{new Date(resp.created_at).toLocaleString()}</span>
                        </div>
                        <div className="space-y-1">
                          {viewingSurvey.questions.map((q) => {
                            const ans = resp.answers?.[q.id];
                            return (
                              <div key={q.id} className="text-xs">
                                <span className="text-muted">{q.question}: </span>
                                <span className="font-mono text-foreground">
                                  {Array.isArray(ans) ? ans.join(', ') : ans !== undefined ? String(ans) : '—'}
                                </span>
                              </div>
                            );
                          })}
                        </div>
                        {resp.active_flags && Object.keys(resp.active_flags).length > 0 && (
                          <div className="flex flex-wrap gap-1 pt-1">
                            {Object.entries(resp.active_flags).map(([k, v]) => (
                              <Badge key={k} className="font-mono text-[10px]">
                                {k}={String(v)}
                              </Badge>
                            ))}
                          </div>
                        )}
                      </div>
                    ))}
                  </div>
                )}
              </div>
            </>
          )}
        </DialogContent>
      </Dialog>
    </div>
  );
}
