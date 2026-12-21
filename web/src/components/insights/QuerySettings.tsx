import { useEffect, useState } from 'react';
import { Plus, X } from 'lucide-react';
import { api, type FilterOperator, type FilterSource, type PathCleaningRule, type ProjectSettings, type PropertyFilter } from '@/lib/api';
import { Button } from '@/components/ui/button';
import { Input } from '@/components/ui/input';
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
 * The project's query settings: which accounts are internal ("Hide test
 * accounts" leaves them out) and how URLs with ids fold into one path.
 */
export function QuerySettings({ projectId }: { projectId: string }) {
  const [settings, setSettings] = useState<ProjectSettings | null>(null);
  const [filters, setFilters] = useState<PropertyFilter[]>([]);
  const [rules, setRules] = useState<PathCleaningRule[]>([]);
  const [status, setStatus] = useState('');

  useEffect(() => {
    api.getProjectSettings(projectId).then((r) => {
      setSettings(r.settings);
      setFilters(r.settings.test_account_filters || []);
      setRules(r.settings.path_cleaning_rules || []);
    });
  }, [projectId]);

  if (!settings) return null;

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

  const setFilter = (i: number, patch: Partial<PropertyFilter>) =>
    setFilters((prev) => prev.map((f, idx) => (idx === i ? { ...f, ...patch } : f)));
  const setRule = (i: number, patch: Partial<PathCleaningRule>) =>
    setRules((prev) => prev.map((r, idx) => (idx === i ? { ...r, ...patch } : r)));

  return (
    <Card className="space-y-5 p-5">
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
          Save
        </Button>
        {status && <span className="text-xs text-muted">{status}</span>}
      </div>
    </Card>
  );
}
