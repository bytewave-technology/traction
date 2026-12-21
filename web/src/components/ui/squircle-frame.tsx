import * as React from 'react';
import { cn } from '@/lib/utils';

/**
 * Apple-style nested squircle gutter frame inspired by Open Analytics.
 * The shadow lives on the outer wrapper so nothing clips it into a hard edge.
 */
export function SquircleFrame({
  header,
  children,
  className,
  innerClassName,
  elevated = true,
}: {
  header?: React.ReactNode;
  children: React.ReactNode;
  className?: string;
  innerClassName?: string;
  elevated?: boolean;
}) {
  return (
    <div
      className={cn(
        'rounded-[24px] sm:rounded-[28px]',
        elevated && 'shadow-[0_1px_2px_rgba(0,0,0,0.06),0_28px_70px_-12px_rgba(0,0,0,0.16)] dark:shadow-[0_1px_2px_rgba(0,0,0,0.35),0_30px_80px_-12px_rgba(0,0,0,0.55)]',
        className
      )}
    >
      <div className="rounded-[24px] sm:rounded-[28px] border border-border bg-sidebar/95 p-1.5 backdrop-blur-sm">
        {header && <div className="px-3.5 py-2">{header}</div>}
        <div
          className={cn(
            'overflow-hidden rounded-[18px] sm:rounded-[22px] border border-border bg-surface',
            innerClassName
          )}
        >
          {children}
        </div>
      </div>
    </div>
  );
}
