import { useEffect, useRef, useState } from 'react';
import { Check, Copy } from 'lucide-react';
import { cn } from '@/lib/utils';

export function CopyButton({
  text,
  label = 'Copy',
  className,
  showText = false,
}: {
  text: string;
  label?: string;
  className?: string;
  showText?: boolean;
}) {
  const [copied, setCopied] = useState(false);
  const timer = useRef<ReturnType<typeof setTimeout> | null>(null);

  useEffect(() => () => { if (timer.current) clearTimeout(timer.current); }, []);

  const handleCopy = async () => {
    try {
      await navigator.clipboard.writeText(text);
    } catch {
      return;
    }
    setCopied(true);
    if (timer.current) clearTimeout(timer.current);
    timer.current = setTimeout(() => setCopied(false), 1600);
  };

  return (
    <button
      type="button"
      onClick={handleCopy}
      aria-label={copied ? 'Copied' : label}
      title={copied ? 'Copied!' : label}
      className={cn(
        'inline-flex items-center justify-center gap-1.5 rounded-md px-2 py-1 text-[11px] font-medium text-muted transition-all duration-150 hover:bg-surface-elevated hover:text-foreground focus-visible:outline-none focus-visible:ring-1 focus-visible:ring-primary',
        copied && 'text-positive hover:text-positive',
        className
      )}
    >
      <span className="relative flex h-3.5 w-3.5 items-center justify-center">
        {copied ? (
          <Check className="h-3.5 w-3.5 text-positive transition-transform duration-150 scale-100" />
        ) : (
          <Copy className="h-3.5 w-3.5 transition-transform duration-150 scale-100" />
        )}
      </span>
      {showText && <span>{copied ? 'Copied' : label}</span>}
    </button>
  );
}
