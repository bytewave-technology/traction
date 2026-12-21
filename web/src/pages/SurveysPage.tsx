import { useCallback, useEffect, useState } from 'react';
import { Bell, MessageSquare, Plus, Send, Trash2 } from 'lucide-react';
import { apiV2, type Survey, type Webhook } from '@/lib/api_v2';
import { useApp } from '@/context/AppContext';
import { Button } from '@/components/ui/button';
import { Input } from '@/components/ui/input';
import { Badge, Card } from '@/components/ui/badge';

export function SurveysPage() {
  const { currentProject } = useApp();
  const [tab, setTab] = useState<'surveys' | 'webhooks'>('surveys');
  const [surveys, setSurveys] = useState<Survey[]>([]);
  const [webhooks, setWebhooks] = useState<Webhook[]>([]);

  const [svName, setSvName] = useState('');
  const [svQ, setSvQ] = useState('How likely are you to recommend this feature?');
  const [svType, setSvType] = useState('nps');
  const [svFlag, setSvFlag] = useState('');
  const [svURL, setSvURL] = useState('');

  const [whName, setWhName] = useState('');
  const [whURL, setWhURL] = useState('');
  const [whFmt, setWhFmt] = useState<Webhook['format']>('slack');
  const [whEvents, setWhEvents] = useState('flag.updated,experiment.guardrail,error.created');

  const load = useCallback(async () => {
    if (!currentProject) return;
    const [sRes, wRes] = await Promise.all([apiV2.listSurveys(currentProject.id), apiV2.listWebhooks(currentProject.id)]);
    setSurveys(sRes.surveys || []);
    setWebhooks(wRes.webhooks || []);
  }, [currentProject]);

  useEffect(() => {
    load();
  }, [load]);

  if (!currentProject) return null;

  return (
    <div className="space-y-5">
      <div>
        <h1 className="text-xl font-normal tracking-tight text-foreground">Surveys &amp; Alerts</h1>
        <p className="mt-0.5 text-xs text-muted">
          In-app micro-surveys targeted by feature flags or URL, plus Slack/Discord/HMAC webhooks.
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
          <Card className="p-4 space-y-2.5">
            <h2 className="text-xs font-semibold text-foreground">Create In-App Survey</h2>
            <Input value={svName} onChange={(e) => setSvName(e.target.value)} placeholder="Beta Feedback NPS" />
            <select value={svType} onChange={(e) => setSvType(e.target.value)} className="h-8 w-full rounded border border-border bg-surface px-2 text-xs">
              <option value="nps">NPS (0–10)</option>
              <option value="yes_no">Yes / No</option>
              <option value="open_text">Open text</option>
            </select>
            <Input value={svQ} onChange={(e) => setSvQ(e.target.value)} placeholder="Question" />
            <div className="grid gap-2 sm:grid-cols-2">
              <Input value={svFlag} onChange={(e) => setSvFlag(e.target.value)} placeholder="Target flag key (opt)" className="font-mono" />
              <Input value={svURL} onChange={(e) => setSvURL(e.target.value)} placeholder="URL contains (opt)" className="font-mono" />
            </div>
            <Button
              size="sm"
              onClick={async () => {
                if (!svName.trim()) return;
                await apiV2.createSurvey(currentProject.id, {
                  name: svName.trim(),
                  active: true,
                  questions: [{ id: 'q1', type: svType, question: svQ.trim() }],
                  targeting: { flag_key: svFlag.trim() || undefined, url_contains: svURL.trim() || undefined },
                });
                setSvName('');
                load();
              }}
            >
              <Plus className="h-3.5 w-3.5" /> Create Survey
            </Button>
          </Card>

          <Card className="p-4 space-y-2">
            {surveys.map((sv) => (
              <div key={sv.id} className="flex items-center justify-between rounded border border-border bg-background p-3 text-xs">
                <div>
                  <div className="flex items-center gap-2">
                    <span className="font-medium text-foreground">{sv.name}</span>
                    <Badge variant={sv.active ? 'positive' : 'default'}>{sv.active ? 'active' : 'paused'}</Badge>
                  </div>
                  <p className="text-[11px] text-muted">
                    {sv.response_count} responses {sv.targeting?.flag_key ? `· flag:${sv.targeting.flag_key}` : ''}
                  </p>
                </div>
                <Button variant="ghost" size="icon" onClick={async () => { await apiV2.deleteSurvey(currentProject.id, sv.id); load(); }}>
                  <Trash2 className="h-3.5 w-3.5" />
                </Button>
              </div>
            ))}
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
                await apiV2.createWebhook(currentProject.id, {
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
                  <Button variant="secondary" size="sm" onClick={async () => { await apiV2.testWebhook(currentProject.id, w.id); load(); }}>
                    <Send className="h-3 w-3" /> Test
                  </Button>
                  <Button variant="ghost" size="icon" onClick={async () => { await apiV2.deleteWebhook(currentProject.id, w.id); load(); }}>
                    <Trash2 className="h-3.5 w-3.5" />
                  </Button>
                </div>
              </div>
            ))}
          </Card>
        </div>
      )}
    </div>
  );
}
