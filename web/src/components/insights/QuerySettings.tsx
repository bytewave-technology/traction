import { useEffect, useState } from 'react';
import { DatabaseBackup, Plus, Trash2, X } from 'lucide-react';
import {
  api,
  type FilterOperator,
  type FilterSource,
  type PathCleaningRule,
  type ProjectSettings,
  type PropertyFilter,
} from '@/lib/api';
import { Button } from '@/components/ui/button';
import { Input } from '@/components/ui/input';
import { Switch } from '@/components/ui/switch';
import { Card } from '@/components/ui/badge';

const select = 'h-8 rounded border border-border bg-surface px-2 text-xs';

const OPERATORS: { id: FilterOperator; label: string }[] = [
  { id: 'not_contains', label: 'does not contain' },
  { id: 'contains', label: 'contains' },
  { id: 'not_equals', label: 'is not' },
  { id: 'equals', label: 'is' },
  { id: 'not_regex', label: 'does not match regex' },
  { id: 'regex', label: 'matches regex' },
];

/**
 * The project's query, SDK, replay, and maintenance settings.
 */
export function QuerySettings({ projectId, orgId }: { projectId: string; orgId?: string }) {
  const [settings, setSettings] = useState<ProjectSettings | null>(null);
  const [filters, setFilters] = useState<PropertyFilter[]>([]);
  const [rules, setRules] = useState<PathCleaningRule[]>([]);
  const [status, setStatus] = useState('');
  const [maintStatus, setMaintStatus] = useState('');
  const [maintBusy, setMaintBusy] = useState(false);

  useEffect(() => {
    setStatus('');
    api.getProjectSettings(projectId).then((r) => {
      setSettings(r.settings);
      setFilters(r.settings.test_account_filters || []);
      setRules(r.settings.path_cleaning_rules || []);
    });
  }, [projectId]);

  if (!settings) return null;

  const patch = (next: Partial<ProjectSettings>) => setSettings((prev) => (prev ? { ...prev, ...next } : prev));

  const save = async () => {
    setStatus('');
    try {
      const res = await api.updateProjectSettings(projectId, {
        ...settings,
        test_account_filters: filters.filter((f) => f.property.trim()),
        path_cleaning_rules: rules.filter((r) => r.regex.trim()),
      });
      setSettings(res.settings);
      setStatus('Saved');
    } catch (e) {
      setStatus(e instanceof Error ? e.message : 'Could not save');
    }
  };

  const runBackup = async () => {
    if (!orgId) return;
    setMaintBusy(true);
    setMaintStatus('');
    try {
      const res = await api.backupNow(orgId);
      setMaintStatus(`Backup created: ${res.path}`);
    } catch (e) {
      setMaintStatus(e instanceof Error ? e.message : 'Backup failed (owner role required)');
    } finally {
      setMaintBusy(false);
    }
  };

  const runPrune = async () => {
    if (!orgId) return;
    setMaintBusy(true);
    setMaintStatus('');
    try {
      const res = await api.pruneNow(orgId);
      setMaintStatus(`Pruned ${res.events_deleted} events and ${res.replays_deleted} replays.`);
    } catch (e) {
      setMaintStatus(e instanceof Error ? e.message : 'Prune failed (owner role required)');
    } finally {
      setMaintBusy(false);
    }
  };

  const setFilter = (i: number, p: Partial<PropertyFilter>) =>
    setFilters((prev) => prev.map((f, idx) => (idx === i ? { ...f, ...p } : f)));
  const setRule = (i: number, p: Partial<PathCleaningRule>) =>
    setRules((prev) => prev.map((r, idx) => (idx === i ? { ...r, ...p } : r)));

  return (
    <Card className="space-y-6 p-5">
      <div className="space-y-3">
        <h2 className="text-xs font-semibold text-foreground">SDK &amp; Replay Settings</h2>
        <div className="grid gap-3 sm:grid-cols-2 lg:grid-cols-3">
          <label className="space-y-1 text-xs text-muted">
            <span>Persistence mode</span>
            <select
              value={settings.persistence_mode || 'cookieless'}
              onChange={(e) => patch({ persistence_mode: e.target.value as ProjectSettings['persistence_mode'] })}
              className={`${select} w-full`}
            >
              <option value="cookieless">Cookieless (privacy-first)</option>
              <option value="localStorage">localStorage</option>
            </select>
          </label>

          <label className="space-y-1 text-xs text-muted">
            <span>Replay sample rate (0–1)</span>
            <Input
              type="number"
              min={0}
              max={1}
              step={0.05}
              value={settings.replay_sample_rate ?? 1}
              onChange={(e) => {
                const v = Math.min(1, Math.max(0, Number(e.target.value) || 0));
                patch({ replay_sample_rate: v });
              }}
              className="h-8 font-mono text-xs"
            />
          </label>

          <label className="space-y-1 text-xs text-muted">
            <span>Retention days</span>
            <Input
              type="number"
              min={1}
              max={3650}
              value={settings.retention_days ?? 90}
              onChange={(e) => patch({ retention_days: Math.max(1, Number(e.target.value) || 90) })}
              className="h-8 font-mono text-xs"
            />
          </label>
        </div>

        <div className="grid gap-3 sm:grid-cols-3">
          <label className="space-y-1 text-xs text-muted">
            <span>Ignored IPs (comma-separated)</span>
            <Input
              value={settings.ignored_ips ?? ''}
              onChange={(e) => patch({ ignored_ips: e.target.value })}
              placeholder="127.0.0.1, 10.0.0.1"
              className="h-8 font-mono text-xs"
            />
          </label>

          <label className="space-y-1 text-xs text-muted">
            <span>Mask text selectors</span>
            <Input
              value={settings.mask_text_selectors ?? ''}
              onChange={(e) => patch({ mask_text_selectors: e.target.value })}
              placeholder=".sensitive, [data-mask]"
              className="h-8 font-mono text-xs"
            />
          </label>

          <label className="space-y-1 text-xs text-muted">
            <span>Block selectors</span>
            <Input
              value={settings.block_selectors ?? ''}
              onChange={(e) => patch({ block_selectors: e.target.value })}
              placeholder=".private-widget"
              className="h-8 font-mono text-xs"
            />
          </label>
        </div>

        <div className="grid gap-2.5 sm:grid-cols-2 lg:grid-cols-4">
          <label className="flex items-center justify-between gap-2 rounded-md border border-border bg-background px-3 py-2 text-xs text-foreground">
            <span>Autocapture</span>
            <Switch checked={Boolean(settings.autocapture)} onCheckedChange={(v) => patch({ autocapture: v })} />
          </label>
          <label className="flex items-center justify-between gap-2 rounded-md border border-border bg-background px-3 py-2 text-xs text-foreground">
            <span>Replay errors only</span>
            <Switch checked={Boolean(settings.replay_errors_only)} onCheckedChange={(v) => patch({ replay_errors_only: v })} />
          </label>
          <label className="flex items-center justify-between gap-2 rounded-md border border-border bg-background px-3 py-2 text-xs text-foreground">
            <span>Capture console</span>
            <Switch checked={Boolean(settings.capture_console)} onCheckedChange={(v) => patch({ capture_console: v })} />
          </label>
          <label className="flex items-center justify-between gap-2 rounded-md border border-border bg-background px-3 py-2 text-xs text-foreground">
            <span>Capture network</span>
            <Switch checked={Boolean(settings.capture_network)} onCheckedChange={(v) => patch({ capture_network: v })} />
          </label>
        </div>
      </div>

      <div className="space-y-2">
        <h2 className="text-xs font-semibold text-foreground">Test accounts</h2>
        <p className="text-xs text-muted">Events matching every rule below count as real traffic. Queries with “Hide test accounts” keep only those.</p>
        {filters.map((f, i) => (
          <div key={i} className="flex flex-wrap items-center gap-2">
            <select value={f.source ?? 'event'} onChange={(e) => setFilter(i, { source: e.target.value as FilterSource })} className={select}>
              <option value="person">Person property</option>
              <option value="event">Event property</option>
            </select>
            <Input value={f.property} onChange={(e) => setFilter(i, { property: e.target.value })} placeholder="email" className="h-8 w-36 font-mono" />
            <select value={f.operator} onChange={(e) => setFilter(i, { operator: e.target.value as FilterOperator })} className={select}>
              {OPERATORS.map((o) => (
                <option key={o.id} value={o.id}>
                  {o.label}
                </option>
              ))}
            </select>
            <Input value={String(f.value ?? '')} onChange={(e) => setFilter(i, { value: e.target.value })} placeholder="@yourcompany.com" className="h-8 w-48 font-mono" />
            <button type="button" aria-label="Remove rule" onClick={() => setFilters((prev) => prev.filter((_, idx) => idx !== i))} className="text-muted hover:text-foreground">
              <X className="h-3.5 w-3.5" />
            </button>
          </div>
        ))}
        <Button variant="ghost" size="sm" onClick={() => setFilters((prev) => [...prev, { source: 'person', property: 'email', operator: 'not_contains', value: '' }])}>
          <Plus className="h-3.5 w-3.5" /> Add rule
        </Button>
      </div>

      <div className="space-y-2">
        <h2 className="text-xs font-semibold text-foreground">Path cleaning</h2>
        <p className="text-xs text-muted">Each regex is replaced by its alias in paths and URL breakdowns, in order: /w/ws_123/p/9 becomes /w/:workspace/p/:project.</p>
        {rules.map((r, i) => (
          <div key={i} className="flex flex-wrap items-center gap-2">
            <Input value={r.regex} onChange={(e) => setRule(i, { regex: e.target.value })} placeholder="/w/[^/]+" className="h-8 w-56 font-mono" />
            <span className="text-xs text-muted">→</span>
            <Input value={r.alias} onChange={(e) => setRule(i, { alias: e.target.value })} placeholder="/w/:workspace" className="h-8 w-56 font-mono" />
            <button type="button" aria-label="Remove rule" onClick={() => setRules((prev) => prev.filter((_, idx) => idx !== i))} className="text-muted hover:text-foreground">
              <X className="h-3.5 w-3.5" />
            </button>
          </div>
        ))}
        <Button variant="ghost" size="sm" onClick={() => setRules((prev) => [...prev, { regex: '', alias: '' }])}>
          <Plus className="h-3.5 w-3.5" /> Add rule
        </Button>
      </div>

      <div className="flex items-center gap-3">
        <Button size="sm" onClick={save}>
          Save settings
        </Button>
        {status && <span className="text-xs text-muted">{status}</span>}
      </div>

      {orgId && (
        <div className="border-t border-border pt-4 space-y-2">
          <h2 className="text-xs font-semibold text-foreground">Database Maintenance (Org Owners)</h2>
          <p className="text-[11px] text-muted">
            Create an online SQLite snapshot (VACUUM INTO) or prune events and replays past the configured retention window.
          </p>
          <div className="flex flex-wrap items-center gap-2">
            <Button variant="secondary" size="sm" onClick={runBackup} disabled={maintBusy}>
              <DatabaseBackup className="h-3.5 w-3.5" /> Backup Now
            </Button>
            <Button variant="outline" size="sm" onClick={runPrune} disabled={maintBusy}>
              <Trash2 className="h-3.5 w-3.5" /> Prune Expired Data
            </Button>
            {maintStatus && <span className="font-mono text-[11px] text-muted">{maintStatus}</span>}
          </div>
        </div>
      )}
    </Card>
  );
}
