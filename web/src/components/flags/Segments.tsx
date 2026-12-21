import { useState } from 'react';
import { MoreHorizontal, Plus, Trash2 } from 'lucide-react';
import { toast } from 'sonner';
import { api, type FlagCondition, type FlagSegment } from '@/lib/api';
import { useInvalidate, useProjectQuery } from '@/lib/query';
import { plural } from '@/lib/utils';
import { useApp } from '@/context/AppContext';
import { Card } from '@/components/ui/badge';
import { Button } from '@/components/ui/button';
import { useConfirm } from '@/components/ui/confirm';
import { Dialog, SheetBody, SheetContent, SheetFooter, SheetHeader } from '@/components/ui/dialog';
import { Field, Input, Textarea } from '@/components/ui/input';
import { DropdownMenu, DropdownMenuContent, DropdownMenuItem, DropdownMenuTrigger } from '@/components/ui/menu';
import { EmptyState, errorMessage, ErrorState, SkeletonRows } from '@/components/ui/page';
import { ConditionsEditor, newCondition } from './RuleEditor';
import { describeCondition } from './shared';

/** Named groups of people that the rules of any flag can use. */
export function Segments() {
  const { currentProject } = useApp();
  const invalidate = useInvalidate();
  const confirm = useConfirm();
  const [creating, setCreating] = useState(false);
  const segments = useProjectQuery(['segments'], (pid) => api.listSegments(pid));
  const list = segments.data?.segments;

  const remove = async (s: FlagSegment) => {
    if (!currentProject) return;
    if (!(await confirm({ title: `Delete ${s.name || s.key}?`, description: 'Rules that use this segment stop matching anyone. This can’t be undone.', action: 'Delete segment' }))) return;
    try {
      await api.deleteSegment(currentProject.id, s.id);
      await invalidate('segments');
      toast.success('Segment deleted');
    } catch (e) {
      toast.error(errorMessage(e));
    }
  };

  return (
    <>
      <Card>
        {segments.isError ? (
          <ErrorState error={segments.error} onRetry={segments.refetch} />
        ) : !list ? (
          <SkeletonRows rows={3} />
        ) : list.length === 0 ? (
          <EmptyState
            title="No segments yet"
            description="A segment is a group of people you name once, such as your own team, and use in the rules of any flag."
            action={<Button onClick={() => setCreating(true)}><Plus className="h-4 w-4" /> New segment</Button>}
          />
        ) : (
          <>
            <ul className="divide-y divide-border">
              {list.map((s) => (
                <li key={s.id} className="flex items-center gap-4 px-5 py-3.5">
                  <div className="min-w-0 flex-1">
                    <div className="truncate font-medium">{s.name || s.key}</div>
                    <div className="truncate text-xs text-muted">
                      {[
                        s.conditions?.length ? s.conditions.map(describeCondition).join(' and ') : '',
                        s.included_ids?.length ? `${plural(s.included_ids.length, 'person', 'people')} added by hand` : '',
                      ].filter(Boolean).join(', plus ') || 'Nobody'}
                    </div>
                  </div>
                  <DropdownMenu>
                    <DropdownMenuTrigger asChild>
                      <Button variant="ghost" size="icon" title="More"><MoreHorizontal className="h-4 w-4" /></Button>
                    </DropdownMenuTrigger>
                    <DropdownMenuContent>
                      <DropdownMenuItem destructive onSelect={() => void remove(s)}><Trash2 /> Delete</DropdownMenuItem>
                    </DropdownMenuContent>
                  </DropdownMenu>
                </li>
              ))}
            </ul>
            <div className="border-t border-border px-4 py-2.5">
              <Button variant="ghost" size="sm" onClick={() => setCreating(true)}><Plus className="h-3.5 w-3.5" /> New segment</Button>
            </div>
          </>
        )}
      </Card>
      <Dialog open={creating} onOpenChange={setCreating}>{creating && <CreateSegment onClose={() => setCreating(false)} />}</Dialog>
    </>
  );
}

function CreateSegment({ onClose }: { onClose: () => void }) {
  const { currentProject } = useApp();
  const invalidate = useInvalidate();
  const [name, setName] = useState('');
  const [conditions, setConditions] = useState<FlagCondition[]>([newCondition()]);
  const [ids, setIds] = useState('');
  const [error, setError] = useState('');
  const [saving, setSaving] = useState(false);

  const submit = async (e: React.FormEvent) => {
    e.preventDefault();
    if (!currentProject) return;
    const included_ids = ids.split(/[\n,]/).map((s) => s.trim()).filter(Boolean);
    const filled = conditions.filter((c) => c.property.trim());
    if (!included_ids.length && !filled.length) {
      setError('Add a condition or at least one person.');
      return;
    }
    setSaving(true);
    try {
      await api.createSegment(currentProject.id, {
        key: name.trim().toLowerCase().replace(/[^a-z0-9]+/g, '_').replace(/^_|_$/g, ''),
        name: name.trim(),
        conditions: filled,
        included_ids,
      });
      await invalidate('segments');
      toast.success('Segment created');
      onClose();
    } catch (err) {
      setError(errorMessage(err));
    } finally {
      setSaving(false);
    }
  };

  return (
    <SheetContent>
      <form onSubmit={submit} className="flex min-h-0 flex-1 flex-col">
        <SheetHeader title="New segment" description="People are in it when every condition holds, or when you add them by hand." />
        <SheetBody className="space-y-6">
          <Field label="Name"><Input value={name} onChange={(e) => setName(e.target.value)} placeholder="Our team" required autoFocus /></Field>
          <div>
            <div className="mb-2 text-xs font-medium">Conditions</div>
            <ConditionsEditor conditions={conditions} onChange={setConditions} options={{ groupTypes: [], segments: [], cohorts: [] }} membership={false} />
          </div>
          <Field label="People added by hand" hint="Their ids, one per line or separated by commas.">
            <Textarea value={ids} onChange={(e) => setIds(e.target.value)} rows={4} />
          </Field>
          {error && <p role="alert" className="text-sm text-negative">{error}</p>}
        </SheetBody>
        <SheetFooter>
          <Button type="button" variant="secondary" onClick={onClose}>Cancel</Button>
          <Button type="submit" disabled={saving}>{saving ? 'Creating…' : 'Create segment'}</Button>
        </SheetFooter>
      </form>
    </SheetContent>
  );
}
