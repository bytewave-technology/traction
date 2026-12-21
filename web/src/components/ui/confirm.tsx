import * as React from 'react';
import { Button } from '@/components/ui/button';
import { Dialog, DialogContent, DialogDescription, DialogHeader, DialogTitle } from '@/components/ui/dialog';

interface ConfirmOptions {
  title: string;
  /** What happens, and whether it can be undone. */
  description?: React.ReactNode;
  /** The button says what it does: "Delete flag", not "OK". */
  action: string;
  destructive?: boolean;
}

const ConfirmContext = React.createContext<(o: ConfirmOptions) => Promise<boolean>>(async () => false);

/** const confirm = useConfirm(); if (await confirm({ title, action })) … */
export const useConfirm = () => React.useContext(ConfirmContext);

export function ConfirmProvider({ children }: { children: React.ReactNode }) {
  const [options, setOptions] = React.useState<ConfirmOptions | null>(null);
  const [open, setOpen] = React.useState(false);
  const resolve = React.useRef<(ok: boolean) => void>(() => {});

  const confirm = React.useCallback((o: ConfirmOptions) => {
    setOptions(o);
    setOpen(true);
    return new Promise<boolean>((r) => {
      resolve.current = r;
    });
  }, []);

  const close = (ok: boolean) => {
    setOpen(false);
    resolve.current(ok);
  };

  return (
    <ConfirmContext.Provider value={confirm}>
      {children}
      <Dialog open={open} onOpenChange={(o) => !o && close(false)}>
        {options && (
          <DialogContent className="max-w-md" role="alertdialog">
            <DialogHeader className="mb-6">
              <DialogTitle>{options.title}</DialogTitle>
              {options.description && <DialogDescription>{options.description}</DialogDescription>}
            </DialogHeader>
            <div className="flex justify-end gap-2">
              <Button variant="secondary" onClick={() => close(false)}>
                Cancel
              </Button>
              <Button variant={options.destructive === false ? 'default' : 'danger'} onClick={() => close(true)}>
                {options.action}
              </Button>
            </div>
          </DialogContent>
        )}
      </Dialog>
    </ConfirmContext.Provider>
  );
}
