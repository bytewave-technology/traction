import type { ReactNode } from 'react';
import { cn } from '@/lib/utils';
import { compact } from './scale';

export interface BarListItem {
  key: string;
  label: ReactNode;
  value: number;
  /** Shown after the value, such as its share. */
  note?: string;
  title?: string;
}

/** Ranked values: the bar runs behind the label, so long names have room. */
export function BarList({
  items,
  onSelect,
  selected,
  selectHint = 'Filter by',
  format = compact,
}: {
  items: BarListItem[];
  onSelect?: (key: string) => void;
  selected?: string;
  selectHint?: string;
  format?: (n: number) => string;
}) {
  const max = Math.max(1, ...items.map((i) => i.value));
  return (
    <ul className="space-y-1">
      {items.map((it) => {
        const row = (
          <>
            <span
              aria-hidden="true"
              className={cn('absolute inset-y-0 left-0 rounded-md bg-primary/12 transition-[width,background-color] group-hover:bg-primary/20 dark:bg-primary/25 dark:group-hover:bg-primary/40', selected === it.key && 'bg-primary/25')}
              style={{ width: `${Math.max(0.5, (it.value / max) * 100)}%` }}
            />
            <span className="relative min-w-0 flex-1 truncate text-left" title={it.title}>
              {it.label}
            </span>
            <span className="relative font-medium tabular-nums">{format(it.value)}</span>
            {it.note !== undefined && <span className="relative w-11 text-right text-xs tabular-nums text-muted">{it.note}</span>}
          </>
        );
        const cls = 'group relative flex h-8 w-full items-center gap-2 rounded-md px-2.5 text-sm';
        return (
          <li key={it.key}>
            {onSelect ? (
              <button type="button" className={cls} aria-pressed={selected === it.key} aria-label={`${selectHint} ${it.key}: ${format(it.value)}`} onClick={() => onSelect(it.key)}>
                {row}
              </button>
            ) : (
              <div className={cls}>{row}</div>
            )}
          </li>
        );
      })}
    </ul>
  );
}
