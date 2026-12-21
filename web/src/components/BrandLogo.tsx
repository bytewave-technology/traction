import { cn } from '@/lib/utils';

export function BrandLogo({
  size = 'md',
  showWordmark = true,
  className,
}: {
  size?: 'sm' | 'md' | 'lg';
  showWordmark?: boolean;
  className?: string;
}) {
  return (
    <span className={cn('inline-flex select-none items-center gap-2', className)}>
      <img src="/favicon.svg" alt={showWordmark ? '' : 'Traction'} className={size === 'sm' ? 'h-6 w-6' : size === 'lg' ? 'h-9 w-9' : 'h-7 w-7'} />
      {showWordmark && (
        <span className={cn('font-semibold tracking-tight', size === 'sm' ? 'text-base' : size === 'lg' ? 'text-xl' : 'text-lg')}>Traction</span>
      )}
    </span>
  );
}
