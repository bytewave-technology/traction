import * as React from 'react';
import { cn } from '@/lib/utils';

export function SkeletonReveal({
  ready,
  skeleton,
  children,
  className,
  contentClassName,
}: {
  ready: boolean;
  skeleton: React.ReactNode;
  children: React.ReactNode;
  className?: string;
  contentClassName?: string;
}) {
  return (
    <div className={cn('relative', className)}>
      {ready ? (
        <div className={cn('skel-in', contentClassName)}>{children}</div>
      ) : (
        <div aria-hidden="true" className={cn('w-full animate-pulse', contentClassName)}>
          {skeleton}
        </div>
      )}
    </div>
  );
}

export function SkeletonBar({ className }: { className?: string }) {
  return <span aria-hidden="true" className={cn('block rounded bg-muted/20', className)} />;
}

export function SkeletonCircle({ className }: { className?: string }) {
  return <span aria-hidden="true" className={cn('block rounded-full bg-muted/20', className)} />;
}
