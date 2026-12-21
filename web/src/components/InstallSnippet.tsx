import { useState } from 'react';
import { Bot, Check, Send, Sparkles } from 'lucide-react';
import { Button } from '@/components/ui/button';
import { CopyButton } from '@/components/ui/copy-button';
import { api } from '@/lib/api';

interface InstallSnippetProps {
  projectId: string;
  publicKey: string;
  onTestSent?: () => void;
  compact?: boolean;
}

function buildAgentPrompt(snippet: string, host: string, publicKey: string): string {
  return [
    'Install Traction Analytics & Feature Flags in this project.',
    '',
    'Browser snippet:',
    snippet,
    '',
    'Optional React/Next.js provider (@traction/react):',
    `<TractionProvider apiKey="${publicKey}" host="${host}">{children}</TractionProvider>`,
    '',
    'Rules:',
    '- If any file already loads /sdk.js or /t.js, do not double-install.',
    '- Keep attributes exactly as given (data-key is public & write-only).',
    '- Place it where the framework expects it:',
    '  - Plain HTML / Vite React / Vue: index.html inside <head>.',
    '  - Next.js App Router: app/layout.tsx using <Script strategy="afterInteractive" />.',
    '  - Next.js Pages Router: pages/_app.tsx.',
    '  - Nuxt: nuxt.config app.head.script.',
    '  - SvelteKit: src/routes/+layout.svelte inside <svelte:head>.',
    '  - Astro: shared layout <head>.',
    '',
    'When finished, list the file(s) you updated.',
  ].join('\n');
}

export function InstallSnippet({ projectId, publicKey, onTestSent, compact }: InstallSnippetProps) {
  const [road, setRoad] = useState<'snippet' | 'react' | 'node' | 'go'>('snippet');
  const [agentCopied, setAgentCopied] = useState(false);
  const [sending, setSending] = useState(false);
  const [sentOk, setSentOk] = useState(false);
  const [error, setError] = useState('');

  const origin = window.location.origin;
  const snippet = `<script defer src="${origin}/sdk.js" data-key="${publicKey}"></script>`;

  const codeByRoad: Record<typeof road, string> = {
    snippet,
    react: `import { TractionProvider, useFeatureFlag } from '@traction/react';\n\n<TractionProvider apiKey="${publicKey}" host="${origin}">\n  <App />\n</TractionProvider>`,
    node: `import { Traction } from 'traction';\n\nconst traction = new Traction({\n  apiKey: process.env.TRACTION_SECRET_KEY!,\n  host: '${origin}',\n  enableLocalEvaluation: true,\n  snapshotPath: './.cache/traction-flags.json',\n});`,
    go: `client := traction.New(traction.Config{\n    APIKey: os.Getenv("TRACTION_SECRET_KEY"),\n    Host:   "${origin}",\n    EnableLocalEvaluation: true,\n    SnapshotPath: "./data/traction-flags.json",\n})`,
  };

  const handleCopyAgentPrompt = async () => {
    try {
      await navigator.clipboard.writeText(buildAgentPrompt(snippet, origin, publicKey));
      setAgentCopied(true);
      setTimeout(() => setAgentCopied(false), 1800);
    } catch {
      // ignore
    }
  };

  const handleSendTest = async () => {
    setSending(true);
    setError('');
    try {
      await api.sendTestEvent(projectId);
      setSentOk(true);
      onTestSent?.();
      setTimeout(() => setSentOk(false), 3500);
    } catch (e) {
      setError(e instanceof Error ? e.message : 'Failed to send test event');
    } finally {
      setSending(false);
    }
  };

  return (
    <div className="space-y-3">
      {/* Open Analytics–inspired two-road mini segmented toggle */}
      {!compact && (
        <div className="flex flex-wrap items-center justify-between gap-2">
          <div className="seg-group">
            {([
              ['snippet', 'Snippet'],
              ['react', 'React'],
              ['node', 'Node'],
              ['go', 'Go'],
            ] as const).map(([id, label]) => (
              <button
                key={id}
                type="button"
                onClick={() => setRoad(id)}
                className={`seg-pill ${road === id ? 'seg-pill-active' : 'seg-pill-idle'}`}
              >
                {label}
              </button>
            ))}
          </div>
          <span className="text-[11px] text-subtle">
            {road === 'snippet'
              ? 'Cookieless by default · auto-tracks SPA routes.'
              : 'Zero-flicker flags & offline snapshot cache.'}
          </span>
        </div>
      )}

      {/* Inset soft code well */}
      <div
        key={road}
        className="pane-in flex items-start justify-between gap-2 rounded-xl bg-secondary/55 border border-border/60 py-2.5 pl-3.5 pr-1.5"
      >
        <pre className="min-w-0 flex-1 overflow-x-auto font-mono text-[11px] leading-5 text-foreground/90">
          <code>{codeByRoad[road]}</code>
        </pre>
        <CopyButton text={codeByRoad[road]} label="Copy code" className="shrink-0" />
      </div>

      {!compact && (
        <div className="flex flex-wrap items-center justify-between gap-2">
          <button
            type="button"
            onClick={handleCopyAgentPrompt}
            className="inline-flex items-center gap-1.5 rounded-lg border border-border bg-surface px-2.5 py-1.5 text-[11px] font-medium text-muted transition-colors hover:bg-surface-elevated hover:text-foreground"
          >
            {agentCopied ? (
              <>
                <Check className="h-3.5 w-3.5 text-positive" />
                <span className="text-positive">Prompt copied</span>
              </>
            ) : (
              <>
                <Bot className="h-3.5 w-3.5" />
                Copy prompt for coding agent
              </>
            )}
          </button>

          <Button
            variant={sentOk ? 'secondary' : 'default'}
            size="sm"
            onClick={handleSendTest}
            disabled={sending}
          >
            {sentOk ? (
              <>
                <Sparkles className="h-3.5 w-3.5 text-positive" />
                Test event received
              </>
            ) : (
              <>
                <Send className="h-3.5 w-3.5" />
                {sending ? 'Sending...' : 'Send test event'}
              </>
            )}
          </Button>
        </div>
      )}
      {error && <p className="text-[11px] text-negative">{error}</p>}
    </div>
  );
}
