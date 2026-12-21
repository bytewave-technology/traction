import type { ReactNode } from 'react';
import { CopyButton } from '@/components/ui/copy-button';
import { cn } from '@/lib/utils';

export interface PropertyRow {
  name: ReactNode;
  value: unknown;
  /** Drawn instead of the value, such as a link. The value is still what is copied. */
  show?: ReactNode;
  copy?: boolean;
}

/** Names and values to read, not JSON. Objects are opened up as `a.b`. */
export function PropertyTable({ rows, className }: { rows: PropertyRow[]; className?: string }) {
  return (
    <dl className={cn('divide-y divide-border rounded-lg border border-border text-sm', className)}>
      {rows.map((r, i) => {
        const text = valueText(r.value);
        return (
          <div key={i} className="group flex min-h-10 items-center gap-3 py-1 pl-3 pr-1.5">
            <dt className="w-28 shrink-0 text-muted [overflow-wrap:anywhere] sm:w-36">{r.name}</dt>
            <dd className="min-w-0 flex-1 py-1 [overflow-wrap:anywhere]">
              {r.show ?? (text === '' ? <span className="text-subtle">Empty</span> : text)}
            </dd>
            {r.copy !== false && text !== '' && (
              <CopyButton
                text={text}
                label="Copy value"
                className="opacity-0 focus-visible:opacity-100 group-hover:opacity-100 [@media(hover:none)]:opacity-100"
              />
            )}
          </div>
        );
      })}
    </dl>
  );
}

function valueText(v: unknown): string {
  if (v === null || v === undefined) return '';
  if (typeof v === 'boolean') return v ? 'Yes' : 'No';
  if (typeof v === 'object') return JSON.stringify(v);
  return String(v);
}

/** Rows for an object of properties, in the order of their names. */
export function propertyRows(props: Record<string, unknown> | null | undefined): PropertyRow[] {
  const out: PropertyRow[] = [];
  const add = (prefix: string, obj: Record<string, unknown>) => {
    for (const [k, v] of Object.entries(obj)) {
      const name = prefix ? `${prefix}.${k}` : k;
      if (v && typeof v === 'object' && !Array.isArray(v) && Object.keys(v).length > 0) add(name, v as Record<string, unknown>);
      else if (Array.isArray(v) && v.every((x) => typeof x !== 'object')) out.push({ name, value: v.join(', ') });
      else out.push({ name, value: v });
    }
  };
  add('', props ?? {});
  return out.sort((a, b) => String(a.name).localeCompare(String(b.name)));
}

export function parseProperties(json: string): Record<string, unknown> {
  try {
    const v = JSON.parse(json || '{}');
    return v && typeof v === 'object' && !Array.isArray(v) ? v : { value: v };
  } catch {
    return json ? { value: json } : {};
  }
}

export function SectionTitle({ children, action }: { children: ReactNode; action?: ReactNode }) {
  return (
    <div className="mb-2 mt-6 flex min-h-7 items-center justify-between gap-3 first:mt-0">
      <h3 className="text-sm font-semibold">{children}</h3>
      {action}
    </div>
  );
}
