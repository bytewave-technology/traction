import { useState } from 'react';
import { useNavigate } from 'react-router-dom';
import { api, type Environment, type FeatureFlag, type FlagVariant } from '@/lib/api';
import { useInvalidate } from '@/lib/query';
import { useProjectPath } from '@/lib/url';
import { useApp } from '@/context/AppContext';
import { Button } from '@/components/ui/button';
import { Dialog, DialogContent, DialogDescription, DialogHeader, DialogTitle } from '@/components/ui/dialog';
import { Field, Input } from '@/components/ui/input';
import { errorMessage, Segmented } from '@/components/ui/page';

type Kind = FeatureFlag['type'];

const STARTERS: Record<Kind, FlagVariant[]> = {
  boolean: [{ key: 'false', name: 'Off', value: false }, { key: 'true', name: 'On', value: true }],
  string: [{ key: 'control', name: 'Control', value: 'control' }, { key: 'variant', name: 'Variant', value: 'variant' }],
  number: [{ key: 'control', name: 'Control', value: 0 }, { key: 'variant', name: 'Variant', value: 1 }],
  json: [{ key: 'control', name: 'Control', value: {} }, { key: 'variant', name: 'Variant', value: { enabled: true } }],
};

const HINTS: Record<Kind, string> = {
  boolean: 'Your code asks whether it is on.',
  string: 'Your code gets one of several texts, such as the name of a version.',
  number: 'Your code gets a number, such as a limit.',
  json: 'Your code gets an object, for several settings at once.',
};

type Audience = 'nobody' | 'some' | 'everyone';
const ROLLOUT: Record<Audience, number> = { nobody: 0, some: 1000, everyone: 10000 };

export function CreateFlag({ open, onClose, env }: { open: boolean; onClose: () => void; env?: Environment }) {
  const { currentProject } = useApp();
  const invalidate = useInvalidate();
  const navigate = useNavigate();
  const path = useProjectPath();
  const [key, setKey] = useState('');
  const [description, setDescription] = useState('');
  const [kind, setKind] = useState<Kind>('boolean');
  const [audience, setAudience] = useState<Audience>('nobody');
  const [saving, setSaving] = useState(false);
  const [error, setError] = useState('');

  const submit = async (e: React.FormEvent) => {
    e.preventDefault();
    if (!currentProject || !env) return;
    setSaving(true);
    setError('');
    try {
      const variants = STARTERS[kind];
      const { flag } = await api.createFlag(currentProject.id, {
        key,
        name: key,
        description: description.trim(),
        type: kind,
        hash_attribute: 'distinct_id',
        variants,
        config: {
          environment_id: env.id, enabled: true, default_variant_key: variants[1].key, off_variant_key: variants[0].key,
          default_weights: {}, rollout_bps: ROLLOUT[audience], rules: [], overrides: [], prerequisites: [],
        },
        reason: 'Created',
      });
      await invalidate('flags');
      setKey('');
      setDescription('');
      navigate(`${path(`flags/${encodeURIComponent(flag.key)}?env=${env.key}`)}`);
    } catch (err) {
      setError(errorMessage(err));
    } finally {
      setSaving(false);
    }
  };

  return (
    <Dialog open={open} onOpenChange={(o) => !o && onClose()}>
      <DialogContent>
        <DialogHeader>
          <DialogTitle>New feature flag</DialogTitle>
          <DialogDescription>You can add rules and change who gets it on the next page.</DialogDescription>
        </DialogHeader>
        <form onSubmit={submit} className="space-y-5">
          <Field label="Key" hint="The name your code asks for. It can’t be changed later." error={error}>
            <Input
              value={key}
              onChange={(e) => setKey(e.target.value.toLowerCase().replace(/[\s]+/g, '-').replace(/[^a-z0-9._-]/g, ''))}
              placeholder="new-checkout"
              className="font-mono"
              autoFocus
              required
            />
          </Field>
          <Field label="What it is for" hint="Optional">
            <Input value={description} onChange={(e) => setDescription(e.target.value)} placeholder="The one-page checkout" />
          </Field>
          <div>
            <div className="mb-1.5 text-xs font-medium">What it returns</div>
            <Segmented label="What it returns" value={kind} onChange={setKind} options={[{ value: 'boolean', label: 'On or off' }, { value: 'string', label: 'Text' }, { value: 'number', label: 'Number' }, { value: 'json', label: 'JSON' }]} />
            <p className="mt-1.5 text-xs text-muted">{HINTS[kind]}</p>
          </div>
          <div>
            <div className="mb-1.5 text-xs font-medium">Who gets it in {env?.name ?? 'this environment'} at first</div>
            <Segmented label="Who gets it" value={audience} onChange={setAudience} options={[{ value: 'nobody', label: 'Nobody' }, { value: 'some', label: '10% of people' }, { value: 'everyone', label: 'Everyone' }]} />
          </div>
          <div className="flex justify-end gap-2">
            <Button type="button" variant="secondary" onClick={onClose}>Cancel</Button>
            <Button type="submit" disabled={saving || !key || !env}>{saving ? 'Creating…' : 'Create flag'}</Button>
          </div>
        </form>
      </DialogContent>
    </Dialog>
  );
}
