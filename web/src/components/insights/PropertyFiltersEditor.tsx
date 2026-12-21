import { Plus, X } from 'lucide-react';
import type { FilterOperator, FilterSource, PropertyFilter } from '@/lib/api';
import { Button } from '@/components/ui/button';
import { Input, Select } from '@/components/ui/input';
import { BUILT_IN_PROPERTIES, capital, CohortPicker, PickOrType, useCohorts, useGroupTypes, usePropertyNames } from './fields';

const OPERATORS: { id: FilterOperator; label: string }[] = [
  { id: 'equals', label: 'is' },
  { id: 'not_equals', label: 'is not' },
  { id: 'contains', label: 'contains' },
  { id: 'not_contains', label: 'does not contain' },
  { id: 'gt', label: 'is more than' },
  { id: 'gte', label: 'is at least' },
  { id: 'lt', label: 'is less than' },
  { id: 'lte', label: 'is at most' },
  { id: 'exists', label: 'is set' },
  { id: 'not_exists', label: 'is not set' },
  { id: 'regex', label: 'matches regex' },
  { id: 'not_regex', label: 'does not match regex' },
];

/** Keeps only the events that match every row. */
export function PropertyFiltersEditor({ filters, onChange }: { filters: PropertyFilter[]; onChange: (next: PropertyFilter[]) => void }) {
  const properties = usePropertyNames();
  const groupTypes = useGroupTypes();
  const cohorts = useCohorts();

  const update = (at: number, patch: Partial<PropertyFilter>) => onChange(filters.map((f, i) => (i === at ? { ...f, ...patch } : f)));

  const setSource = (at: number, source: FilterSource) => {
    if (source === 'cohort') {
      return update(at, { source, property: 'cohort', operator: 'in', value: cohorts[0]?.id ?? '', group_type: undefined });
    }
    const wasCohort = filters[at].source === 'cohort';
    update(at, {
      source,
      property: '',
      operator: wasCohort ? 'equals' : filters[at].operator,
      value: wasCohort ? '' : filters[at].value,
      group_type: source === 'group' ? (groupTypes[0]?.group_type ?? '') : undefined,
    });
  };

  return (
    <div>
      <div className="mb-1.5 text-xs font-medium">Only count events where</div>
      {filters.map((f, i) => {
        const source = f.source ?? 'event';
        const known = (source === 'person' ? properties.person : source === 'event' ? properties.event : []).map((p) => ({ value: p, label: p }));
        return (
          <div key={i} className="mb-2 flex items-start gap-1">
            <div className="grid min-w-0 flex-1 grid-cols-2 gap-2 sm:flex sm:flex-wrap">
              <Select aria-label="What to look at" value={source} className="sm:w-28" onChange={(e) => setSource(i, e.target.value as FilterSource)}>
                <option value="event">Event</option>
                <option value="person">Person</option>
                {(groupTypes.length > 0 || source === 'group') && <option value="group">Group</option>}
                {(cohorts.length > 0 || source === 'cohort') && <option value="cohort">Cohort</option>}
              </Select>
              {source === 'group' && (
                <Select aria-label="Group type" value={f.group_type ?? ''} className="sm:w-36" onChange={(e) => update(i, { group_type: e.target.value })}>
                  {!f.group_type && <option value="">Choose…</option>}
                  {groupTypes.map((g) => <option key={g.group_type} value={g.group_type}>{capital(g.group_type)}</option>)}
                </Select>
              )}
              {source === 'cohort' ? (
                <>
                  <Select aria-label="Condition" value={f.operator} className="sm:w-32" onChange={(e) => update(i, { operator: e.target.value as FilterOperator })}>
                    <option value="in">is in</option>
                    <option value="not_in">is not in</option>
                  </Select>
                  <div className="col-span-2 sm:w-52">
                    <CohortPicker empty="Choose a cohort…" value={String(f.value ?? '')} onChange={(value) => update(i, { value })} />
                  </div>
                </>
              ) : (
                <>
                  {source === 'group' ? (
                    <Input aria-label="Property" value={f.property} placeholder="Property" className="sm:w-44" onChange={(e) => update(i, { property: e.target.value })} />
                  ) : (
                    <PickOrType
                      label="Property"
                      value={f.property}
                      onChange={(property) => update(i, { property })}
                      placeholder="Property…"
                      other="Type a property…"
                      className="sm:w-44"
                      groups={source === 'event' ? [{ label: 'Visit', options: BUILT_IN_PROPERTIES }, { label: 'Event', options: known }] : [{ options: known }]}
                    />
                  )}
                  <Select aria-label="Condition" value={f.operator} className="sm:w-40" onChange={(e) => update(i, { operator: e.target.value as FilterOperator })}>
                    {OPERATORS.map((o) => <option key={o.id} value={o.id}>{o.label}</option>)}
                  </Select>
                  {f.operator !== 'exists' && f.operator !== 'not_exists' && (
                    <Input aria-label="Value" value={String(f.value ?? '')} placeholder="Value" className="sm:w-44" onChange={(e) => update(i, { value: e.target.value })} />
                  )}
                </>
              )}
            </div>
            <Button variant="ghost" size="icon" title="Remove this filter" className="mt-0.5" onClick={() => onChange(filters.filter((_, x) => x !== i))}>
              <X className="h-4 w-4" />
            </Button>
          </div>
        );
      })}
      <Button variant="secondary" size="sm" onClick={() => onChange([...filters, { source: 'event', property: '', operator: 'equals', value: '' }])}>
        <Plus className="h-3.5 w-3.5" /> Add filter
      </Button>
    </div>
  );
}
