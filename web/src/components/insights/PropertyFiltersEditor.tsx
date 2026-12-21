import { Plus, X } from 'lucide-react';
import type { Cohort, FilterOperator, FilterSource, GroupType, PropertyFilter } from '@/lib/api';
import { Button } from '@/components/ui/button';
import { Input } from '@/components/ui/input';

const selectCls = 'h-8 rounded border border-border bg-surface px-2 text-xs';

const VALUE_OPERATORS: { id: FilterOperator; label: string }[] = [
  { id: 'equals', label: 'equals' },
  { id: 'not_equals', label: 'not equals' },
  { id: 'contains', label: 'contains' },
  { id: 'not_contains', label: 'does not contain' },
  { id: 'regex', label: 'matches regex' },
  { id: 'not_regex', label: 'does not match regex' },
  { id: 'gt', label: '>' },
  { id: 'gte', label: '>=' },
  { id: 'lt', label: '<' },
  { id: 'lte', label: '<=' },
  { id: 'exists', label: 'exists' },
  { id: 'not_exists', label: 'does not exist' },
];

const COHORT_OPERATORS: { id: FilterOperator; label: string }[] = [
  { id: 'in', label: 'in cohort' },
  { id: 'not_in', label: 'not in cohort' },
];

interface PropertyFiltersEditorProps {
  filters: PropertyFilter[];
  onChange: (next: PropertyFilter[]) => void;
  cohorts?: Cohort[];
  groupTypes?: GroupType[];
  label?: string;
}

export function PropertyFiltersEditor({
  filters,
  onChange,
  cohorts = [],
  groupTypes = [],
  label = 'Filters',
}: PropertyFiltersEditorProps) {
  const update = (idx: number, patch: Partial<PropertyFilter>) => {
    onChange(filters.map((f, i) => (i === idx ? { ...f, ...patch } : f)));
  };

  const changeSource = (idx: number, source: FilterSource) => {
    if (source === 'cohort') {
      update(idx, {
        source,
        property: 'cohort',
        operator: 'in',
        value: cohorts[0]?.id ?? '',
        group_type: undefined,
      });
    } else if (source === 'group') {
      update(idx, {
        source,
        property: filters[idx].property === 'cohort' ? '' : filters[idx].property,
        operator: ['in', 'not_in'].includes(filters[idx].operator) ? 'equals' : filters[idx].operator,
        group_type: filters[idx].group_type || groupTypes[0]?.group_type || '',
      });
    } else {
      update(idx, {
        source,
        property: filters[idx].property === 'cohort' ? '' : filters[idx].property,
        operator: ['in', 'not_in'].includes(filters[idx].operator) ? 'equals' : filters[idx].operator,
        group_type: undefined,
      });
    }
  };

  const add = () => {
    onChange([
      ...filters,
      { source: 'event', property: '', operator: 'equals', value: '' },
    ]);
  };

  const remove = (idx: number) => {
    onChange(filters.filter((_, i) => i !== idx));
  };

  return (
    <div className="space-y-2">
      <div className="flex items-center gap-2">
        <span className="text-[11px] font-medium text-muted">{label}</span>
        <Button variant="ghost" size="sm" onClick={add} className="h-7 px-2 text-xs">
          <Plus className="h-3 w-3" /> Add filter
        </Button>
      </div>

      {filters.length > 0 && (
        <div className="space-y-1.5">
          {filters.map((f, idx) => {
            const source = (f.source ?? 'event') as FilterSource;
            const isCohort = source === 'cohort';
            const hideValue = f.operator === 'exists' || f.operator === 'not_exists';
            return (
              <div key={idx} className="flex flex-wrap items-center gap-1.5">
                <select
                  value={source}
                  onChange={(e) => changeSource(idx, e.target.value as FilterSource)}
                  className={selectCls}
                >
                  <option value="event">Event</option>
                  <option value="person">Person</option>
                  <option value="group">Group</option>
                  <option value="cohort">Cohort</option>
                </select>

                {source === 'group' && (
                  groupTypes.length > 0 ? (
                    <select
                      value={f.group_type ?? ''}
                      onChange={(e) => update(idx, { group_type: e.target.value })}
                      className={selectCls}
                    >
                      <option value="">group type…</option>
                      {groupTypes.map((g) => (
                        <option key={g.group_type} value={g.group_type}>
                          {g.group_type}
                        </option>
                      ))}
                    </select>
                  ) : (
                    <Input
                      value={f.group_type ?? ''}
                      onChange={(e) => update(idx, { group_type: e.target.value })}
                      placeholder="group type"
                      className="h-8 w-28 font-mono text-xs"
                    />
                  )
                )}

                {!isCohort && (
                  <Input
                    value={f.property}
                    onChange={(e) => update(idx, { property: e.target.value })}
                    placeholder={source === 'person' ? 'email' : 'country or prop'}
                    className="h-8 w-36 font-mono text-xs"
                  />
                )}

                <select
                  value={f.operator}
                  onChange={(e) => update(idx, { operator: e.target.value as FilterOperator })}
                  className={selectCls}
                >
                  {(isCohort ? COHORT_OPERATORS : VALUE_OPERATORS).map((op) => (
                    <option key={op.id} value={op.id}>
                      {op.label}
                    </option>
                  ))}
                </select>

                {!hideValue && (
                  isCohort && cohorts.length > 0 ? (
                    <select
                      value={String(f.value ?? '')}
                      onChange={(e) => update(idx, { value: e.target.value })}
                      className={selectCls}
                    >
                      <option value="">Select cohort…</option>
                      {cohorts.map((c) => (
                        <option key={c.id} value={c.id}>
                          {c.name}
                        </option>
                      ))}
                    </select>
                  ) : (
                    <Input
                      value={String(f.value ?? '')}
                      onChange={(e) => update(idx, { value: e.target.value })}
                      placeholder={isCohort ? 'cohort_id' : 'value'}
                      className="h-8 w-40 font-mono text-xs"
                    />
                  )
                )}

                <button
                  type="button"
                  aria-label="Remove filter"
                  onClick={() => remove(idx)}
                  className="rounded p-1 text-muted hover:text-foreground"
                >
                  <X className="h-3.5 w-3.5" />
                </button>
              </div>
            );
          })}
        </div>
      )}
    </div>
  );
}
