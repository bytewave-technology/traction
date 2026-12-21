import { useState } from 'react';
import { toast } from 'sonner';
import { useApp } from '@/context/AppContext';
import { Card } from '@/components/ui/badge';
import { Button } from '@/components/ui/button';
import { errorMessage } from '@/components/ui/page';
import { Switch } from '@/components/ui/switch';
import { cn } from '@/lib/utils';

/** What was edited over what is saved. Clears itself with `reset`. */
export function useDraft<T extends object>(saved: T) {
  const [changes, setChanges] = useState<Partial<T>>({});
  const draft = { ...saved, ...changes };
  const dirty = (Object.keys(changes) as (keyof T)[]).some((k) => JSON.stringify(changes[k]) !== JSON.stringify(saved[k]));
  return {
    draft,
    dirty,
    set: (next: Partial<T>) => setChanges((prev) => ({ ...prev, ...next })),
    reset: () => setChanges({}),
  };
}

/** True for owners and admins, who are the ones the server lets change settings. */
export function useCanAdmin() {
  const { currentOrg } = useApp();
  return currentOrg?.role === 'owner' || currentOrg?.role === 'admin';
}

/** A group of settings saved together. */
export function SettingsForm({
  title,
  description,
  dirty,
  onSave,
  onDiscard,
  children,
}: {
  title: string;
  description?: React.ReactNode;
  dirty: boolean;
  onSave: () => Promise<unknown>;
  onDiscard: () => void;
  children: React.ReactNode;
}) {
  const canEdit = useCanAdmin();
  const [saving, setSaving] = useState(false);
  return (
    <Card>
      <form
        onSubmit={async (e) => {
          e.preventDefault();
          setSaving(true);
          try {
            await onSave();
            toast.success('Saved');
          } catch (err) {
            toast.error(errorMessage(err));
          } finally {
            setSaving(false);
          }
        }}
      >
        <SectionHead title={title} description={description} />
        <fieldset disabled={!canEdit} className="min-w-0 space-y-5 px-5 pb-5">
          {children}
        </fieldset>
        <div className="flex min-h-[57px] flex-wrap items-center justify-end gap-2 border-t border-border px-5 py-2.5">
          {canEdit ? (
            <>
              {dirty && (
                <Button type="button" variant="ghost" onClick={onDiscard}>
                  Discard
                </Button>
              )}
              <Button type="submit" disabled={!dirty || saving}>
                {saving ? 'Saving…' : 'Save'}
              </Button>
            </>
          ) : (
            <p className="mr-auto text-xs text-muted">Only owners and admins can change this.</p>
          )}
        </div>
      </form>
    </Card>
  );
}

export function SectionHead({ title, description, action }: { title: React.ReactNode; description?: React.ReactNode; action?: React.ReactNode }) {
  return (
    <div className="flex flex-wrap items-start justify-between gap-3 px-5 pb-4 pt-4">
      <div className="min-w-0 flex-1 basis-64">
        <h2 className="text-base">{title}</h2>
        {description && <p className="mt-0.5 max-w-xl text-sm text-muted">{description}</p>}
      </div>
      {action}
    </div>
  );
}

/** A yes-or-no setting with what it does beside it. */
export function ToggleRow({
  label,
  hint,
  checked,
  onChange,
  className,
}: {
  label: string;
  hint?: React.ReactNode;
  checked: boolean;
  onChange: (v: boolean) => void;
  className?: string;
}) {
  return (
    <label className={cn('flex cursor-pointer items-start justify-between gap-6', className)}>
      <span className="min-w-0">
        <span className="block text-sm font-medium">{label}</span>
        {hint && <span className="mt-0.5 block text-xs text-muted">{hint}</span>}
      </span>
      <Switch checked={checked} onCheckedChange={onChange} className="mt-0.5" />
    </label>
  );
}
