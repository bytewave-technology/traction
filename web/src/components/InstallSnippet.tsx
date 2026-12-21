import { useState } from 'react';
import { Check, Copy, Send, Sparkles } from 'lucide-react';
import { Button } from '@/components/ui/button';
import { api } from '@/lib/api';

interface InstallSnippetProps {
  projectId: string;
  publicKey: string;
  onTestSent?: () => void;
  compact?: boolean;
}

export function InstallSnippet({ projectId, publicKey, onTestSent, compact }: InstallSnippetProps) {
  const [copied, setCopied] = useState(false);
  const [sending, setSending] = useState(false);
  const [sentOk, setSentOk] = useState(false);
  const [error, setError] = useState('');

  const origin = window.location.origin;
  const snippet = `<script defer src="${origin}/sdk.js" data-key="${publicKey}"></script>`;

  const handleCopy = async () => {
    try {
      await navigator.clipboard.writeText(snippet);
      setCopied(true);
      setTimeout(() => setCopied(false), 1800);
    } catch {
      // ignore clipboard errors
    }
  };

  const handleSendTest = async () => {
    setSending(true);
    setError('');
    try {
      await api.sendTestEvent(projectId);
      setSentOk(true);
      onTestSent?.();
      setTimeout(() => setSentOk(false), 4000);
    } catch (e) {
      setError(e instanceof Error ? e.message : 'Failed to send test event');
    } finally {
      setSending(false);
    }
  };

  return (
    <div className="space-y-2.5">
      <div className="flex items-center justify-between gap-2 rounded-md border border-border bg-background px-3 py-2.5">
        <code className="block overflow-x-auto font-mono text-[11px] text-foreground whitespace-nowrap">
          {snippet}
        </code>
        <Button variant="secondary" size="sm" onClick={handleCopy} className="shrink-0">
          {copied ? <Check className="h-3.5 w-3.5 text-positive" /> : <Copy className="h-3.5 w-3.5" />}
          {copied ? 'Copied' : 'Copy'}
        </Button>
      </div>

      {!compact && (
        <div className="flex flex-wrap items-center justify-between gap-2">
          <p className="text-[11px] text-muted">
            Paste inside <code className="font-mono text-foreground">&lt;head&gt;</code>. Cookieless by
            default, auto-captures pageviews &amp; SPA routes.
          </p>
          <Button
            variant={sentOk ? 'secondary' : 'default'}
            size="sm"
            onClick={handleSendTest}
            disabled={sending}
          >
            {sentOk ? (
              <>
                <Sparkles className="h-3.5 w-3.5 text-positive" />
                Test Event Received
              </>
            ) : (
              <>
                <Send className="h-3.5 w-3.5" />
                {sending ? 'Sending...' : 'Send Test Event'}
              </>
            )}
          </Button>
        </div>
      )}
      {error && <p className="text-[11px] text-negative">{error}</p>}
    </div>
  );
}
