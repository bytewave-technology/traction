import { CopyButton } from '@/components/ui/copy-button';
import { cn } from '@/lib/utils';

export function CodeBlock({ code, file, className, wrap }: { code: string; file?: string; className?: string; wrap?: boolean }) {
  return (
    <div className={cn('overflow-hidden rounded-lg border border-border bg-surface-elevated', className)}>
      <div className="flex h-9 items-center justify-between border-b border-border pl-3.5 pr-1">
        <span className="text-xs text-muted">{file ?? 'Code'}</span>
        <CopyButton text={code} label="Copy" showText />
      </div>
      <pre className={cn('max-h-96 overflow-auto px-3.5 py-3 text-xs leading-5', wrap && 'whitespace-pre-wrap [overflow-wrap:anywhere]')} tabIndex={0}>
        <code className="text-[1em]">{code}</code>
      </pre>
    </div>
  );
}
