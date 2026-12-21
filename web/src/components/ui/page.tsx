import * as React from 'react';
import { AlertTriangle } from 'lucide-react';
import { Button } from '@/components/ui/button';
import { cn } from '@/lib/utils';

/** The top of every page: what it is, what it is for, and what to do there. */
export function PageHeader({
  title,
  description,
  actions,
  children,
}: {
  title: React.ReactNode;
  description?: React.ReactNode;
  actions?: React.ReactNode;
  children?: React.ReactNode;
}) {
  return (
    <header className="mb-5">
      <div className="flex flex-wrap items-start justify-between gap-x-6 gap-y-3">
        <div className="min-w-0">
          <h1 className="text-xl font-semibold">{title}</h1>
          {description && <p className="mt-0.5 max-w-2xl text-sm text-muted">{description}</p>}
        </div>
        {actions && <div className="flex flex-wrap items-center gap-2">{actions}</div>}
      </div>
      {children}
    </header>
  );
}

/** Underlined tabs. Pair with useUrlState so a tab can be linked to. */
export function Tabs<T extends string>({
  value,
  onChange,
  tabs,
  className,
  label = 'Sections',
}: {
  value: T;
  onChange: (v: T) => void;
  tabs: { value: T; label: string; count?: number }[];
  className?: string;
  label?: string;
}) {
  // On a narrow screen the chosen tab may be past the edge: bring it in.
  const strip = React.useRef<HTMLDivElement>(null);
  React.useEffect(() => {
    const el = strip.current;
    const tab = el?.querySelector('[aria-selected=true]');
    if (!el || !tab) return;
    const [outer, inner] = [el.getBoundingClientRect(), tab.getBoundingClientRect()];
    if (inner.left < outer.left || inner.right > outer.right) el.scrollLeft += inner.left - outer.left;
  }, [value]);
  return (
    <div ref={strip} role="tablist" aria-label={label} className={cn('flex gap-5 overflow-x-auto border-b border-border [scrollbar-width:none]', className)}>
      {tabs.map((t) => (
        <button
          key={t.value}
          type="button"
          role="tab"
          aria-selected={t.value === value}
          onClick={() => onChange(t.value)}
          className={cn(
            '-mb-px whitespace-nowrap border-b-2 pb-2.5 pt-1 text-sm font-medium transition-colors focus-visible:-outline-offset-2',
            t.value === value ? 'border-accent text-foreground' : 'border-transparent text-muted hover:text-foreground'
          )}
        >
          {t.label}
          {t.count !== undefined && <span className="ml-1.5 text-xs font-normal tabular-nums text-subtle">{t.count}</span>}
        </button>
      ))}
    </div>
  );
}

export function Segmented<T extends string>({
  value,
  onChange,
  options,
  label,
  className,
}: {
  value: T;
  onChange: (v: T) => void;
  options: { value: T; label: React.ReactNode; title?: string }[];
  label: string;
  className?: string;
}) {
  return (
    <div role="radiogroup" aria-label={label} className={cn('seg-group', className)}>
      {options.map((o) => (
        <button
          key={o.value}
          type="button"
          role="radio"
          aria-checked={o.value === value}
          title={o.title}
          onClick={() => onChange(o.value)}
          className={cn('seg-pill', o.value === value ? 'seg-pill-active' : 'seg-pill-idle')}
        >
          {o.label}
        </button>
      ))}
    </div>
  );
}

/** Nothing here yet: say what will be, and offer the way to get it. */
export function EmptyState({
  title,
  description,
  action,
  className,
}: {
  title: string;
  description?: React.ReactNode;
  action?: React.ReactNode;
  className?: string;
}) {
  return (
    <div className={cn('flex flex-col items-center px-6 py-14 text-center', className)}>
      <h3 className="text-base font-semibold">{title}</h3>
      {description && <p className="mt-1 max-w-md text-sm text-muted">{description}</p>}
      {action && <div className="mt-5 flex flex-wrap justify-center gap-2">{action}</div>}
    </div>
  );
}

export function ErrorState({ error, onRetry, className }: { error: unknown; onRetry?: () => void; className?: string }) {
  return (
    <div role="alert" className={cn('flex flex-col items-center px-6 py-12 text-center', className)}>
      <AlertTriangle className="h-5 w-5 text-warning" aria-hidden="true" />
      <h3 className="mt-2.5 text-base font-semibold">This didn’t load</h3>
      <p className="mt-1 max-w-md text-sm text-muted [overflow-wrap:anywhere]">{errorMessage(error)}</p>
      {onRetry && (
        <Button variant="secondary" size="sm" className="mt-4" onClick={onRetry}>
          Try again
        </Button>
      )}
    </div>
  );
}

export function errorMessage(e: unknown): string {
  if (e instanceof TypeError) return 'The server can’t be reached. Check that it is running and try again.';
  return e instanceof Error && e.message ? e.message : 'Something went wrong.';
}

export function SkeletonRows({ rows = 6, className }: { rows?: number; className?: string }) {
  return (
    <div aria-hidden="true" className={cn('animate-pulse space-y-4 p-5', className)}>
      {Array.from({ length: rows }, (_, i) => (
        <div key={i} className="flex justify-between gap-8">
          <span className="h-4 rounded bg-secondary" style={{ width: `${58 - ((i * 17) % 34)}%` }} />
          <span className="h-4 w-16 rounded bg-secondary" />
        </div>
      ))}
    </div>
  );
}
