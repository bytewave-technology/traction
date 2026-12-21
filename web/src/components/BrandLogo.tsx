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
  const iconSize = size === 'sm' ? 'h-5 w-5' : size === 'lg' ? 'h-7 w-7' : 'h-6 w-6';
  const textSize = size === 'sm' ? 'text-[13px]' : size === 'lg' ? 'text-base' : 'text-sm';

  return (
    <span className={cn('inline-flex items-center gap-2 select-none', className)}>
      <img src="/favicon.svg" alt="Traction" className={cn(iconSize, 'rounded-[6px]')} />
      {showWordmark && (
        <span className={cn('font-semibold tracking-tight text-foreground', textSize)}>
          Traction
        </span>
      )}
    </span>
  );
}
