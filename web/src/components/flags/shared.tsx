import { toast } from 'sonner';
import { api, type Environment, type FeatureFlag, type FlagCondition, type FlagConfig, type FlagRuleGroup } from '@/lib/api';
import { useInvalidate, useProjectQuery } from '@/lib/query';
import { useUrlState } from '@/lib/url';
import { useApp } from '@/context/AppContext';
import { errorMessage, Segmented } from '@/components/ui/page';

/** The operators of the server's evaluator, in words. */
export const OPERATORS: { value: string; label: string; noValue?: boolean }[] = [
  { value: 'equals', label: 'is' },
  { value: 'not_equals', label: 'is not' },
  { value: 'in', label: 'is one of' },
  { value: 'not_in', label: 'is none of' },
  { value: 'contains', label: 'contains' },
  { value: 'not_contains', label: 'does not contain' },
  { value: 'starts_with', label: 'starts with' },
  { value: 'ends_with', label: 'ends with' },
  { value: 'gt', label: 'is more than' },
  { value: 'gte', label: 'is at least' },
  { value: 'lt', label: 'is less than' },
  { value: 'lte', label: 'is at most' },
  { value: 'semver_gte', label: 'is version or later' },
  { value: 'semver_lt', label: 'is before version' },
  { value: 'exists', label: 'is set', noValue: true },
  { value: 'not_exists', label: 'is not set', noValue: true },
  { value: 'is_true', label: 'is true', noValue: true },
  { value: 'is_false', label: 'is false', noValue: true },
  { value: 'regex', label: 'matches regex' },
];

/** Operators that test membership of a group of people, not a property. */
export const MEMBERSHIP: Record<string, { kind: 'segment' | 'cohort'; label: string }> = {
  in_segment: { kind: 'segment', label: 'is in segment' },
  not_in_segment: { kind: 'segment', label: 'is not in segment' },
  in_cohort: { kind: 'cohort', label: 'is in cohort' },
  not_in_cohort: { kind: 'cohort', label: 'is not in cohort' },
};

export function describeCondition(c: FlagCondition): string {
  const member = MEMBERSHIP[c.operator];
  if (member) return `${member.label} ${c.value || '…'}`;
  const op = OPERATORS.find((o) => o.value === c.operator);
  const who = c.source?.startsWith('group:') ? `${c.source.slice(6)} ` : '';
  return `${who}${c.property || '…'} ${op?.label ?? c.operator}${op?.noValue ? '' : ` ${Array.isArray(c.value) ? c.value.join(', ') : (c.value ?? '…')}`}`;
}

export function describeRule(r: FlagRuleGroup): string {
  if (r.or_groups?.length) return r.or_groups.map((g) => g.map(describeCondition).join(' and ')).join(', or ');
  return r.conditions.map(describeCondition).join(' and ');
}

export const percent = (bps: number) => `${Number((bps / 100).toFixed(2))}%`;

/** Who gets the flag, in a few words. */
export function describeServing(f: FeatureFlag): string {
  const c = f.config;
  if (!c?.enabled) return 'Off for everyone';
  const weights = Object.entries(c.default_weights ?? {}).filter(([, w]) => w > 0);
  const rest = weights.length
    ? `Split ${weights.map(([k, w]) => `${k} ${percent(w)}`).join(', ')}`
    : c.rollout_bps >= 10000
      ? 'Everyone'
      : c.rollout_bps > 0
        ? `${percent(c.rollout_bps)} of people`
        : '';
  const extra = [
    c.rules?.length ? `${c.rules.length} ${c.rules.length === 1 ? 'rule' : 'rules'}` : '',
    c.overrides?.length ? `${c.overrides.length} chosen by hand` : '',
  ].filter(Boolean);
  if (!rest) return extra.length ? `Only ${extra.join(' and ')}` : 'Nobody yet';
  return [rest, ...extra].join(', ');
}

/** The environment whose flags are shown, kept in the address. */
export function useEnvironment() {
  const envs = useProjectQuery(['environments'], (pid) => api.listEnvironments(pid));
  const [key, setKey] = useUrlState<string>('env', '');
  const list = envs.data?.environments ?? [];
  const env: Environment | undefined = list.find((e) => e.key === key) ?? list.find((e) => e.is_default) ?? list[0];
  return { env, envs: list, setEnv: (k: string) => setKey(k), error: envs.error };
}

export function EnvironmentPicker({ env, envs, onChange }: { env?: Environment; envs: Environment[]; onChange: (key: string) => void }) {
  if (envs.length < 2 || !env) return null;
  return <Segmented label="Environment" value={env.key} onChange={onChange} options={envs.map((e) => ({ value: e.key, label: e.name }))} />;
}

/** Turns a flag on or off at once, and offers to undo it. */
export function useToggleFlag(env?: Environment) {
  const { currentProject } = useApp();
  const invalidate = useInvalidate();
  const save = async (f: FeatureFlag, config: FlagConfig, reason: string) => {
    if (!currentProject || !env) return;
    await api.updateFlagConfig(currentProject.id, f.id, env.id, config, reason);
    await invalidate('flags');
    await invalidate('flag-history', f.id);
  };
  return async (f: FeatureFlag, enabled: boolean) => {
    if (!env || !f.config) return;
    const before = f.config;
    try {
      await save(f, { ...before, enabled }, enabled ? 'Turned on' : 'Turned off');
      toast.success(`${f.key} is ${enabled ? 'on' : 'off'} in ${env.name}`, {
        action: {
          label: 'Undo',
          onClick: () => void save(f, before, enabled ? 'Turned off again' : 'Turned on again').catch((e) => toast.error(errorMessage(e))),
        },
      });
    } catch (e) {
      toast.error(errorMessage(e));
    }
  };
}
