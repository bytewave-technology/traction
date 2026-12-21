import { useCallback, useEffect, useState } from 'react';
import { Building2, Plus, Trash2, Users } from 'lucide-react';
import { apiV2, type Cohort, type EvalTraceResult, type GroupRecord, type Person } from '@/lib/api_v2';
import { useApp } from '@/context/AppContext';
import { Button } from '@/components/ui/button';
import { Input } from '@/components/ui/input';
import { Badge, Card } from '@/components/ui/badge';
import { Dialog, DialogContent, DialogHeader, DialogTitle } from '@/components/ui/dialog';

export function PersonsPage() {
  const { currentProject } = useApp();
  const [tab, setTab] = useState<'persons' | 'groups' | 'cohorts'>('persons');
  const [search, setSearch] = useState('');
  const [persons, setPersons] = useState<Person[]>([]);
  const [groups, setGroups] = useState<GroupRecord[]>([]);
  const [cohorts, setCohorts] = useState<Cohort[]>([]);
  const [selected, setSelected] = useState<{
    person: Person;
    events: { id: string; event_name: string; pathname: string; timestamp: string }[];
    flags: Record<string, EvalTraceResult>;
  } | null>(null);

  const [gType, setGType] = useState('organization');
  const [gKey, setGKey] = useState('');
  const [gProps, setGProps] = useState('{"plan":"pro"}');

  const [cName, setCName] = useState('');
  const [cEvent, setCEvent] = useState('');
  const [cDays, setCDays] = useState(30);

  const load = useCallback(async () => {
    if (!currentProject) return;
    const [pRes, gRes, cRes] = await Promise.all([
      apiV2.listPersons(currentProject.id, search),
      apiV2.listGroups(currentProject.id),
      apiV2.listCohorts(currentProject.id),
    ]);
    setPersons(pRes.persons || []);
    setGroups(gRes.groups || []);
    setCohorts(cRes.cohorts || []);
  }, [currentProject, search]);

  useEffect(() => {
    load();
  }, [load]);

  if (!currentProject) return null;

  return (
    <div className="space-y-5">
      <div>
        <h1 className="text-xl font-normal tracking-tight text-foreground">Persons &amp; Groups</h1>
        <p className="mt-0.5 text-xs text-muted">
          Unified identity profiles (anonymous → identified merge), B2B tenant groups, and dynamic cohorts.
        </p>
      </div>

      <div className="seg-group">
        {[
          { id: 'persons', label: `Persons (${persons.length})`, icon: Users },
          { id: 'groups', label: `Groups (${groups.length})`, icon: Building2 },
          { id: 'cohorts', label: `Cohorts (${cohorts.length})`, icon: Plus },
        ].map((t) => (
          <button
            key={t.id}
            type="button"
            onClick={() => setTab(t.id as typeof tab)}
            className={`seg-pill ${tab === t.id ? 'seg-pill-active' : 'seg-pill-idle'}`}
          >
            <t.icon className="h-3.5 w-3.5" /> {t.label}
          </button>
        ))}
      </div>

      {tab === 'persons' && (
        <div className="space-y-3">
          <Input value={search} onChange={(e) => setSearch(e.target.value)} placeholder="Search by distinct_id, email, or property..." className="max-w-sm" />
          <Card className="divide-y divide-border">
            {persons.length === 0 ? (
              <div className="p-8 text-center text-xs text-muted">No identified persons yet. Call <code className="font-mono">traction.identify(id, traits)</code>.</div>
            ) : (
              persons.map((p) => (
                <button
                  key={p.id}
                  type="button"
                  onClick={async () => setSelected(await apiV2.getPerson(currentProject.id, p.id))}
                  className="flex w-full items-center justify-between px-4 py-3 text-left text-xs hover:bg-surface-elevated"
                >
                  <div>
                    <div className="font-mono font-semibold text-foreground">
                      {String(p.properties?.email || p.distinct_ids?.[0] || p.id)}
                    </div>
                    <div className="text-[11px] text-muted">
                      {(p.distinct_ids || []).length} linked ID(s) · {JSON.stringify(p.properties).slice(0, 80)}
                    </div>
                  </div>
                  <span className="font-mono text-[10px] text-subtle">{new Date(p.last_seen_at).toLocaleDateString()}</span>
                </button>
              ))
            )}
          </Card>
        </div>
      )}

      {tab === 'groups' && (
        <div className="grid gap-4 lg:grid-cols-2">
          <Card className="p-4 space-y-2.5">
            <h2 className="text-xs font-semibold text-foreground">Add / Update Group (B2B Tenant)</h2>
            <Input value={gType} onChange={(e) => setGType(e.target.value)} placeholder="organization / workspace" className="font-mono" />
            <Input value={gKey} onChange={(e) => setGKey(e.target.value)} placeholder="org_acme" className="font-mono" />
            <Input value={gProps} onChange={(e) => setGProps(e.target.value)} placeholder='{"plan":"pro"}' className="font-mono" />
            <Button
              size="sm"
              onClick={async () => {
                if (!gKey.trim()) return;
                let props = {};
                try { props = JSON.parse(gProps); } catch { /* ignore */ }
                await apiV2.upsertGroup(currentProject.id, { group_type: gType.trim(), group_key: gKey.trim(), properties: props });
                setGKey('');
                load();
              }}
            >
              Save Group
            </Button>
          </Card>
          <Card className="p-4 space-y-2">
            {groups.map((g) => (
              <div key={`${g.group_type}:${g.group_key}`} className="rounded border border-border bg-background p-2.5 text-xs font-mono">
                <div className="flex items-center gap-2">
                  <Badge variant="primary">{g.group_type}</Badge>
                  <span className="text-foreground">{g.group_key}</span>
                </div>
                <p className="mt-1 text-[10px] text-muted">{JSON.stringify(g.properties)}</p>
              </div>
            ))}
          </Card>
        </div>
      )}

      {tab === 'cohorts' && (
        <div className="grid gap-4 lg:grid-cols-2">
          <Card className="p-4 space-y-2.5">
            <h2 className="text-xs font-semibold text-foreground">Create Dynamic Cohort</h2>
            <Input value={cName} onChange={(e) => setCName(e.target.value)} placeholder="Power Users" />
            <Input value={cEvent} onChange={(e) => setCEvent(e.target.value)} placeholder="Event name (e.g. deploy_succeeded)" className="font-mono" />
            <Input type="number" value={cDays} onChange={(e) => setCDays(Number(e.target.value))} placeholder="Days lookback" className="font-mono" />
            <Button
              size="sm"
              onClick={async () => {
                if (!cName.trim() || !cEvent.trim()) return;
                await apiV2.createCohort(currentProject.id, {
                  name: cName.trim(),
                  definition: { match: 'all', conditions: [{ kind: 'event', event: cEvent.trim(), min_count: 1, days: cDays }] },
                });
                setCName('');
                setCEvent('');
                load();
              }}
            >
              Create Cohort
            </Button>
          </Card>
          <Card className="p-4 space-y-2">
            {cohorts.map((c) => (
              <div key={c.id} className="flex items-center justify-between rounded border border-border bg-background p-2.5 text-xs">
                <div>
                  <span className="font-medium text-foreground">{c.name}</span>
                  <p className="text-[11px] text-muted">{c.member_count} members</p>
                </div>
                <Button variant="ghost" size="icon" onClick={async () => { await apiV2.deleteCohort(currentProject.id, c.id); load(); }}>
                  <Trash2 className="h-3.5 w-3.5" />
                </Button>
              </div>
            ))}
          </Card>
        </div>
      )}

      <Dialog open={Boolean(selected)} onOpenChange={(o) => !o && setSelected(null)}>
        <DialogContent className="max-w-2xl max-h-[85vh] overflow-y-auto">
          {selected && (
            <>
              <DialogHeader>
                <DialogTitle className="font-mono text-sm">{String(selected.person.properties?.email || selected.person.id)}</DialogTitle>
              </DialogHeader>
              <div className="space-y-4 text-xs">
                <div>
                  <div className="text-[10px] uppercase text-subtle mb-1">Linked distinct_ids</div>
                  <div className="flex flex-wrap gap-1.5">
                    {(selected.person.distinct_ids || []).map((d) => <Badge key={d} className="font-mono">{d}</Badge>)}
                  </div>
                </div>
                <div>
                  <div className="text-[10px] uppercase text-subtle mb-1">Traits</div>
                  <pre className="rounded bg-background p-2 font-mono text-[11px]">{JSON.stringify(selected.person.properties, null, 2)}</pre>
                </div>
                <div>
                  <div className="text-[10px] uppercase text-subtle mb-1">Evaluated Flags (default env)</div>
                  <div className="flex flex-wrap gap-1.5">
                    {Object.values(selected.flags || {}).map((f) => (
                      <Badge key={f.flag_key} variant={f.enabled ? 'positive' : 'default'} className="font-mono">
                        {f.flag_key}: {f.variant}
                      </Badge>
                    ))}
                  </div>
                </div>
                <div>
                  <div className="text-[10px] uppercase text-subtle mb-1">Recent Timeline</div>
                  <div className="space-y-1 max-h-56 overflow-y-auto">
                    {selected.events.map((ev) => (
                      <div key={ev.id} className="flex justify-between rounded bg-background px-2.5 py-1.5 font-mono text-[11px]">
                        <span>{ev.event_name} <span className="text-muted">{ev.pathname}</span></span>
                        <span className="text-subtle">{new Date(ev.timestamp).toLocaleString()}</span>
                      </div>
                    ))}
                  </div>
                </div>
              </div>
            </>
          )}
        </DialogContent>
      </Dialog>
    </div>
  );
}
