import { Component, type ReactNode } from 'react';
import { Button } from '@/components/ui/button';
import { cn } from '@/lib/utils';

/** Keeps a page that breaks from taking the rest of the screen with it. Give it
 *  a `key` that changes with the page, so moving on starts afresh. */
export class ErrorBoundary extends Component<{ children: ReactNode; full?: boolean }, { error: Error | null }> {
  state = { error: null as Error | null };

  static getDerivedStateFromError(error: Error) {
    return { error };
  }

  componentDidCatch(error: Error) {
    // A page left open across an upgrade asks for a file that is gone: the new
    // version is one reload away. Once, so a server that is down doesn't loop.
    if (!/dynamically imported module|module script failed/i.test(error.message)) return;
    const last = Number(sessionStorage.getItem('traction_reloaded') || 0);
    if (Date.now() - last < 30_000) return;
    sessionStorage.setItem('traction_reloaded', String(Date.now()));
    window.location.reload();
  }

  render() {
    const { error } = this.state;
    if (!error) return this.props.children;
    return (
      <div role="alert" className={cn('flex flex-col items-center justify-center px-6 text-center', this.props.full ? 'min-h-dvh' : 'min-h-[60vh]')}>
        <h1 className="text-xl">This page stopped working</h1>
        <p className="mt-2 max-w-md text-sm text-muted">Your data is safe. Reload to try again; if it keeps happening, report the message below.</p>
        <code className="mt-4 max-w-xl rounded-lg bg-secondary px-3 py-2 text-xs [overflow-wrap:anywhere]">{error.message}</code>
        <Button className="mt-5" onClick={() => window.location.reload()}>Reload</Button>
      </div>
    );
  }
}
