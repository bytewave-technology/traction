import { useState } from 'react';
import { useNavigate } from 'react-router-dom';
import { LayoutDashboard } from 'lucide-react';
import { toast } from 'sonner';
import { api, type InsightKind } from '@/lib/api';
import { useInvalidate, useProjectQuery } from '@/lib/query';
import { useProjectPath } from '@/lib/url';
import { useApp } from '@/context/AppContext';
import { Button } from '@/components/ui/button';
import { Dialog, DialogContent, DialogDescription, DialogHeader, DialogTitle } from '@/components/ui/dialog';
import { Field, Input, Select } from '@/components/ui/input';
import { errorMessage } from '@/components/ui/page';

const NEW = 'new';

/** Puts the query on screen on a dashboard. */
export function SaveInsight({
  kind,
  config,
  defaultName,
  disabled,
  secondary,
}: {
  kind: InsightKind;
  config: Record<string, unknown>;
  defaultName: string;
  disabled?: boolean;
  /** When saving over the insight being edited is the main action. */
  secondary?: boolean;
}) {
  const [open, setOpen] = useState(false);
  return (
    <>
      <Button variant={secondary ? 'secondary' : 'default'} disabled={disabled} onClick={() => setOpen(true)}>
        {!secondary && <LayoutDashboard className="h-4 w-4" />}
        {secondary ? 'Save a copy' : 'Save to dashboard'}
      </Button>
      <Dialog open={open} onOpenChange={setOpen}>
        <DialogContent className="max-w-md">
          <DialogHeader>
            <DialogTitle>Save to a dashboard</DialogTitle>
            <DialogDescription>It is drawn again with fresh numbers each time the dashboard opens.</DialogDescription>
          </DialogHeader>
          <SaveForm kind={kind} config={config} defaultName={defaultName} onDone={() => setOpen(false)} />
        </DialogContent>
      </Dialog>
    </>
  );
}

function SaveForm({ kind, config, defaultName, onDone }: { kind: InsightKind; config: Record<string, unknown>; defaultName: string; onDone: () => void }) {
  const { currentProject } = useApp();
  const navigate = useNavigate();
  const path = useProjectPath();
  const invalidate = useInvalidate();
  const list = useProjectQuery(['dashboards'], (pid) => api.listDashboards(pid));
  const dashboards = list.data?.dashboards ?? [];
  const [name, setName] = useState(defaultName);
  const [picked, setPicked] = useState('');
  const [newName, setNewName] = useState('');
  const [error, setError] = useState('');
  const [saving, setSaving] = useState(false);
  const target = picked || (dashboards[0]?.id ?? NEW);

  const save = async (e: React.FormEvent) => {
    e.preventDefault();
    if (!currentProject) return;
    setSaving(true);
    setError('');
    try {
      const pid = currentProject.id;
      const dashboard = target === NEW ? (await api.createDashboard(pid, newName.trim())).dashboard : dashboards.find((d) => d.id === target)!;
      // A second try must not make a second dashboard.
      if (target === NEW) {
        await invalidate('dashboards');
        setPicked(dashboard.id);
      }
      await api.createInsight(pid, { name: name.trim(), kind, query_config: config, dashboard_id: dashboard.id });
      invalidate('dashboard', dashboard.id);
      invalidate('insights');
      toast.success(`Saved to ${dashboard.name}`, { action: { label: 'Open', onClick: () => navigate(path(`dashboards/${dashboard.id}`)) } });
      onDone();
    } catch (err) {
      setError(errorMessage(err));
      setSaving(false);
    }
  };

  return (
    <form onSubmit={save} className="space-y-4">
      <Field label="Name"><Input value={name} onChange={(e) => setName(e.target.value)} required autoFocus /></Field>
      <Field label="Dashboard">
        <Select value={target} onChange={(e) => setPicked(e.target.value)} disabled={list.isLoading}>
          {dashboards.map((d) => <option key={d.id} value={d.id}>{d.name}</option>)}
          <option value={NEW}>New dashboard…</option>
        </Select>
      </Field>
      {target === NEW && !list.isLoading && (
        <Field label="Name of the new dashboard"><Input value={newName} onChange={(e) => setNewName(e.target.value)} placeholder="Growth" required /></Field>
      )}
      {error && <p role="alert" className="text-sm text-negative">{error}</p>}
      <div className="flex justify-end gap-2 pt-1">
        <Button type="button" variant="secondary" onClick={onDone}>Cancel</Button>
        <Button type="submit" disabled={saving || list.isLoading}>{saving ? 'Saving…' : 'Save'}</Button>
      </div>
    </form>
  );
}
