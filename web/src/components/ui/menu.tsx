import * as React from 'react';
import * as Menu from '@radix-ui/react-dropdown-menu';
import { cn } from '@/lib/utils';

export const DropdownMenu = Menu.Root;
export const DropdownMenuTrigger = Menu.Trigger;

export function DropdownMenuContent({ className, align = 'end', ...props }: React.ComponentPropsWithoutRef<typeof Menu.Content>) {
  return (
    <Menu.Portal>
      <Menu.Content
        align={align}
        sideOffset={6}
        collisionPadding={12}
        className={cn(
          'z-50 max-h-[min(70vh,var(--radix-dropdown-menu-content-available-height))] min-w-48 animate-pop-in overflow-y-auto rounded-xl border border-border-strong bg-surface p-1 shadow-card-lg',
          className
        )}
        {...props}
      />
    </Menu.Portal>
  );
}

export function DropdownMenuItem({
  className,
  destructive,
  ...props
}: React.ComponentPropsWithoutRef<typeof Menu.Item> & { destructive?: boolean }) {
  return (
    <Menu.Item
      className={cn(
        'flex cursor-pointer select-none items-center gap-2.5 rounded-lg px-2.5 py-2 text-sm outline-none data-[disabled]:pointer-events-none data-[highlighted]:bg-secondary data-[disabled]:opacity-50 [&_svg]:h-4 [&_svg]:w-4 [&_svg]:shrink-0',
        destructive ? 'text-negative' : 'text-foreground [&_svg]:text-muted',
        className
      )}
      {...props}
    />
  );
}

export function DropdownMenuLabel(props: React.ComponentPropsWithoutRef<typeof Menu.Label>) {
  return <Menu.Label className="px-2.5 pb-1 pt-2 text-2xs font-medium text-subtle" {...props} />;
}

export function DropdownMenuSeparator() {
  return <Menu.Separator className="my-1 h-px bg-border" />;
}
