import * as React from 'react';
import { cn } from '@/lib/utils';

export const Input = React.forwardRef<HTMLInputElement, React.InputHTMLAttributes<HTMLInputElement>>(
  ({ className, ...props }, ref) => <input className={cn('field', className)} ref={ref} {...props} />
);
Input.displayName = 'Input';

export const Textarea = React.forwardRef<HTMLTextAreaElement, React.TextareaHTMLAttributes<HTMLTextAreaElement>>(
  ({ className, ...props }, ref) => <textarea className={cn('field h-auto py-2', className)} ref={ref} {...props} />
);
Textarea.displayName = 'Textarea';

/** The browser's own select, dressed as our inputs: it works with a keyboard,
 *  a screen reader and a phone without any help. */
export const Select = React.forwardRef<HTMLSelectElement, React.SelectHTMLAttributes<HTMLSelectElement>>(
  ({ className, ...props }, ref) => <select className={cn('field', className)} ref={ref} {...props} />
);
Select.displayName = 'Select';

/** A labelled form field. The label wraps the control, so no ids are needed. */
export function Field({
  label,
  hint,
  error,
  children,
  className,
}: {
  label: React.ReactNode;
  hint?: React.ReactNode;
  error?: string;
  children: React.ReactNode;
  className?: string;
}) {
  return (
    <label className={cn('block', className)}>
      <span className="mb-1.5 block text-xs font-medium text-foreground">{label}</span>
      {children}
      {error ? (
        <span className="mt-1.5 block text-xs text-negative">{error}</span>
      ) : (
        hint && <span className="mt-1.5 block text-xs text-muted">{hint}</span>
      )}
    </label>
  );
}
