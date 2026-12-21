import { useEffect, useRef, useState } from 'react';
import { Search, X } from 'lucide-react';
import { Input } from '@/components/ui/input';
import { cn } from '@/lib/utils';

/** The search box of a list. It waits for a pause in typing before it reports,
 *  and the / key focuses it. */
export function SearchInput({
  value,
  onChange,
  label,
  suggestions,
  className,
}: {
  value: string;
  onChange: (v: string) => void;
  /** What it searches; also the placeholder. */
  label: string;
  suggestions?: string[];
  className?: string;
}) {
  const [text, setText] = useState(value);
  const sent = useRef(value);
  const report = useRef(onChange);
  report.current = onChange;

  useEffect(() => {
    // Changed from outside: a link, the back button.
    if (value !== sent.current) {
      sent.current = value;
      setText(value);
    }
  }, [value]);

  useEffect(() => {
    if (text.trim() === sent.current) return;
    const t = setTimeout(() => {
      sent.current = text.trim();
      report.current(sent.current);
    }, 250);
    return () => clearTimeout(t);
  }, [text]);

  return (
    <div className={cn('relative w-full sm:w-72', className)}>
      <Search className="pointer-events-none absolute left-3 top-2.5 h-4 w-4 text-subtle" aria-hidden="true" />
      <Input
        data-search
        value={text}
        aria-label={label}
        placeholder={label}
        list={suggestions ? 'search-suggestions' : undefined}
        onChange={(e) => setText(e.target.value)}
        onKeyDown={(e) => {
          if (e.key === 'Escape') {
            if (text) setText('');
            else e.currentTarget.blur();
          }
        }}
        className="pl-9 pr-9 [&::-webkit-calendar-picker-indicator]:!hidden"
      />
      {text && (
        <button
          type="button"
          aria-label="Clear the search"
          onClick={() => setText('')}
          className="absolute right-1 top-1 inline-flex h-7 w-7 items-center justify-center rounded-md text-muted hover:bg-secondary hover:text-foreground"
        >
          <X className="h-3.5 w-3.5" />
        </button>
      )}
      {suggestions && (
        <datalist id="search-suggestions">
          {suggestions.map((s) => (
            <option key={s} value={s} />
          ))}
        </datalist>
      )}
    </div>
  );
}
