import * as React from 'react';
import { cva, type VariantProps } from 'class-variance-authority';
import { cn } from '@/lib/utils';

const badgeVariants = cva(
  'inline-flex items-center gap-1 rounded-full px-2 py-0.5 text-[10.5px] font-medium border transition-colors whitespace-nowrap',
  {
    variants: {
      variant: {
        default: 'bg-secondary/70 text-muted border-transparent',
        primary: 'bg-primary/12 text-primary border-primary/20',
        positive: 'bg-positive/12 text-positive border-positive/20',
        negative: 'bg-negative/12 text-negative border-negative/20',
        warning: 'bg-warning/12 text-warning border-warning/20',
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
      className={cn(
        'rounded-xl border border-border bg-surface shadow-card transition-colors',
        className
      )}
      {...props}
    />
  );
}

export function CardInset({ className, ...props }: React.HTMLAttributes<HTMLDivElement>) {
  return (
    <div
      className={cn('rounded-lg bg-secondary/50 border border-border/60 p-3', className)}
      {...props}
    />
  );
}
