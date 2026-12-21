import * as React from 'react';
import { cva, type VariantProps } from 'class-variance-authority';
import { cn } from '@/lib/utils';

const badgeVariants = cva(
  'inline-flex items-center gap-1 rounded px-1.5 py-0.5 text-[11px] font-medium border transition-colors',
  {
    variants: {
      variant: {
        default: 'bg-surface-elevated text-muted border-border',
        primary: 'bg-primary/15 text-primary border-primary/25',
        positive: 'bg-positive/10 text-positive border-positive/25',
        negative: 'bg-negative/10 text-negative border-negative/25',
        warning: 'bg-warning/10 text-warning border-warning/25',
      },
    },
    defaultVariants: {
      variant: 'default',
    },
  }
);

export interface BadgeProps
  extends React.HTMLAttributes<HTMLSpanElement>,
    VariantProps<typeof badgeVariants> {}

export function Badge({ className, variant, ...props }: BadgeProps) {
  return <span className={cn(badgeVariants({ variant }), className)} {...props} />;
}

export function Card({ className, ...props }: React.HTMLAttributes<HTMLDivElement>) {
  return (
    <div
      className={cn('rounded-lg border border-border bg-surface transition-colors', className)}
      {...props}
    />
  );
}
