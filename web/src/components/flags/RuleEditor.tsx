import { X, Plus } from 'lucide-react';
import type { Cohort, FlagCondition, FlagSegment } from '@/lib/api';
import { Button } from '@/components/ui/button';
import { Input, Select } from '@/components/ui/input';
import { MEMBERSHIP, OPERATORS } from './shared';

export interface RuleOptions {
  groupTypes: string[];
  segments: FlagSegment[];
  cohorts: Cohort[];
}

export const newCondition = (): FlagCondition => ({ property: '', operator: 'equals', value: '' });

/** Conditions that must all hold. The subject says what is tested: a person's
 *  property, a group's, or whether they belong to a segment or cohort. */
export function ConditionsEditor({
  conditions,
  onChange,
  options,
  membership = true,
}: {
  conditions: FlagCondition[];
  onChange: (c: FlagCondition[]) => void;
  options: RuleOptions;
  /** Segments cannot be built from other segments. */
  membership?: boolean;
}) {
  const set = (i: number, patch: Partial<FlagCondition>) => onChange(conditions.map((c, j) => (j === i ? { ...c, ...patch } : c)));

  return (
    <div className="space-y-2">
      {conditions.map((c, i) => {
        const member = MEMBERSHIP[c.operator];
        const subject = member ? member.kind : c.source || 'person';
        const op = OPERATORS.find((o) => o.value === c.operator);
        const sources = [...options.groupTypes.map((g) => `group:${g}`)];
        if (c.source?.startsWith('group:') && !sources.includes(c.source)) sources.push(c.source);
        const choices = member?.kind === 'segment' ? options.segments.map((s) => ({ id: s.key, name: s.name || s.key })) : options.cohorts.map((x) => ({ id: x.id, name: x.name }));
        return (
          <div key={i} className="grid grid-cols-[2.25rem_minmax(0,1fr)_2rem] items-center gap-2">
            <span className="text-xs text-muted">{i === 0 ? 'If' : 'and'}</span>
            <div className="flex min-w-0 flex-wrap gap-2">
              <Select
                aria-label="What to test"
                className="w-32 flex-none"
                value={subject}
                onChange={(e) => {
                  const v = e.target.value;
                  if (v === 'segment' || v === 'cohort') set(i, { source: undefined, property: 'distinct_id', operator: `in_${v}`, value: '' });
                  else set(i, { source: v === 'person' ? undefined : v, ...(member ? { property: '', operator: 'equals', value: '' } : {}) });
                }}
              >
                <option value="person">person</option>
                {sources.map((s) => <option key={s} value={s}>{s.slice(6)}</option>)}
                {membership && <option value="segment">segment</option>}
                {membership && <option value="cohort">cohort</option>}
              </Select>
              {member ? (
                <>
                  <Select aria-label="Condition" className="w-32 flex-none" value={c.operator.startsWith('not_') ? 'not' : 'in'} onChange={(e) => set(i, { operator: `${e.target.value === 'not' ? 'not_' : ''}in_${member.kind}` })}>
                    <option value="in">is in</option>
                    <option value="not">is not in</option>
                  </Select>
                  <Select aria-label={member.kind} className="min-w-32 flex-1" value={String(c.value ?? '')} onChange={(e) => set(i, { value: e.target.value })}>
                    <option value="">Choose a {member.kind}…</option>
                    {choices.map((x) => <option key={x.id} value={x.id}>{x.name}</option>)}
                  </Select>
                </>
              ) : (
                <>
                  <Input aria-label="Property" className="min-w-28 flex-1" value={c.property} onChange={(e) => set(i, { property: e.target.value })} placeholder={subject === 'person' ? 'plan' : 'name'} />
                  <Select aria-label="Condition" className="w-40 flex-none" value={c.operator} onChange={(e) => set(i, { operator: e.target.value })}>
                    {!op && <option value={c.operator}>{c.operator}</option>}
                    {OPERATORS.map((o) => <option key={o.value} value={o.value}>{o.label}</option>)}
                  </Select>
                  {!op?.noValue && (
                    <Input
                      aria-label="Value"
                      className="min-w-28 flex-1"
                      value={Array.isArray(c.value) ? c.value.join(', ') : String(c.value ?? '')}
                      onChange={(e) => set(i, { value: e.target.value })}
                      placeholder={c.operator === 'in' || c.operator === 'not_in' ? 'pro, team' : 'pro'}
                    />
                  )}
                </>
              )}
            </div>
            <Button variant="ghost" size="icon" title="Remove condition" type="button" disabled={conditions.length === 1} onClick={() => onChange(conditions.filter((_, j) => j !== i))}>
              <X className="h-4 w-4" />
            </Button>
          </div>
        );
      })}
      <Button variant="ghost" size="sm" type="button" className="ml-9" onClick={() => onChange([...conditions, newCondition()])}>
        <Plus className="h-3.5 w-3.5" /> Add a condition
      </Button>
    </div>
  );
}
