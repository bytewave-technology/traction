import { useMemo, useState } from 'react';
import { Link } from 'react-router-dom';
import { Globe } from 'lucide-react';
import { toast } from 'sonner';
import { api, type ProjectSettings } from '@/lib/api';
import { useInvalidate, useProjectQuery } from '@/lib/query';
import { useProjectPath } from '@/lib/url';
import { useApp } from '@/context/AppContext';
import { useCanAdmin, useDraft } from '@/components/settings/form';
import { Button } from '@/components/ui/button';
import { Dialog, DialogContent, DialogDescription, DialogHeader, DialogTitle } from '@/components/ui/dialog';
import { Field, Select } from '@/components/ui/input';
import { errorMessage } from '@/components/ui/page';

export type CalendarSettings = Pick<ProjectSettings, 'timezone' | 'week_start'>;

const offsetOf = (zone: string) =>
  new Intl.DateTimeFormat('en-US', { timeZone: zone, timeZoneName: 'longOffset' }).formatToParts(new Date()).find((p) => p.type === 'timeZoneName')!.value.replace('GMT', 'UTC');

function zoneLabel(zone: string) {
  const name = zone.replace(/_/g, ' ');
  if (zone === 'UTC') return name;
  try {
    return `${name} (${offsetOf(zone)})`;
  } catch {
    return name; // The server knows a time zone this browser does not.
  }
}

/** Where a day and a week begin: in Settings, and on the pages with charts. */
export function CalendarFields({ timezone, week_start, set }: CalendarSettings & { set: (c: Partial<CalendarSettings>) => void }) {
  const { near, others } = useMemo(() => {
    const near = [...new Set([Intl.DateTimeFormat().resolvedOptions().timeZone, 'UTC', timezone])];
    const others = Intl.supportedValuesOf('timeZone').filter((z) => !near.includes(z));
    const option = (z: string) => ({ value: z, label: zoneLabel(z) });
    return { near: near.map(option), others: others.map(option) };
  }, [timezone]);
  return (
    <>
      <Field label="Time zone" hint="Charts and date ranges start each day at midnight here.">
        <Select value={timezone} onChange={(e) => set({ timezone: e.target.value })}>
          <optgroup label="Suggested">{near.map((z) => <option key={z.value} value={z.value}>{z.label}</option>)}</optgroup>
          <optgroup label="All time zones">{others.map((z) => <option key={z.value} value={z.value}>{z.label}</option>)}</optgroup>
        </Select>
      </Field>
      <Field label="Weeks start on">
        <Select value={week_start} onChange={(e) => set({ week_start: e.target.value as CalendarSettings['week_start'] })}>
          <option value="monday">Monday</option>
          <option value="sunday">Sunday</option>
        </Select>
      </Field>
    </>
  );
}

export const useProjectSettings = () => useProjectQuery(['settings'], (pid) => api.getProjectSettings(pid)).data?.settings;

/** The time zone the charts on a page are in. Admins change it right there. */
export function TimeZoneButton() {
  const settings = useProjectSettings();
  const [open, setOpen] = useState(false);
  if (!settings) return null;
  const city = settings.timezone.split('/').pop()!.replace(/_/g, ' ');
  return (
    <>
      <Button variant="ghost" className="px-2 text-muted" title={`Days are in ${zoneLabel(settings.timezone)}`} onClick={() => setOpen(true)}>
        <Globe className="h-4 w-4" /> {city}
      </Button>
      <Dialog open={open} onOpenChange={setOpen}>
        <DialogContent className="max-w-md">
          <CalendarDialog settings={settings} onClose={() => setOpen(false)} />
        </DialogContent>
      </Dialog>
    </>
  );
}

function CalendarDialog({ settings, onClose }: { settings: ProjectSettings; onClose: () => void }) {
  const { currentProject } = useApp();
  const canEdit = useCanAdmin();
  const invalidate = useInvalidate();
  const path = useProjectPath();
  const { draft, dirty, set } = useDraft<CalendarSettings>({ timezone: settings.timezone, week_start: settings.week_start });
  const [saving, setSaving] = useState(false);
  return (
    <form
      className="space-y-4"
      onSubmit={async (e) => {
        e.preventDefault();
        setSaving(true);
        try {
          await api.updateProjectSettings(currentProject!.id, { ...settings, ...draft });
          toast.success('Saved');
          onClose();
          // Every chart of the project counts its days again.
          await invalidate();
        } catch (err) {
          toast.error(errorMessage(err));
          setSaving(false);
        }
      }}
    >
      <DialogHeader>
        <DialogTitle>Days and weeks</DialogTitle>
        <DialogDescription>
          Applies to every chart of {currentProject?.name}, for everyone on your team. It is also in <Link to={path('settings')} className="link">Settings</Link>.
        </DialogDescription>
      </DialogHeader>
      <fieldset disabled={!canEdit} className="min-w-0 space-y-4">
        <CalendarFields {...draft} set={set} />
      </fieldset>
      <div className="flex items-center justify-end gap-2 pt-1">
        {!canEdit && <p className="mr-auto text-xs text-muted">Only owners and admins can change this.</p>}
        <Button type="button" variant="secondary" onClick={onClose}>{canEdit ? 'Cancel' : 'Close'}</Button>
        {canEdit && <Button type="submit" disabled={!dirty || saving}>{saving ? 'Saving…' : 'Save'}</Button>}
      </div>
    </form>
  );
}
