import type { Project } from '@/lib/api';

export type InstallMethod = 'html' | 'react' | 'node' | 'go' | 'posthog' | 'agent';

export const INSTALL_METHODS: { value: InstallMethod; label: string }[] = [
  { value: 'html', label: 'HTML' },
  { value: 'react', label: 'React' },
  { value: 'node', label: 'Node' },
  { value: 'go', label: 'Go' },
  { value: 'posthog', label: 'From PostHog' },
  { value: 'agent', label: 'Coding agent' },
];

export interface InstallStep {
  text: string;
  code: string;
  file?: string;
}

/** What to paste to send events from each place. The server hands out its own
 *  SDKs, so they always match it and nothing comes from a registry. */
export function installSteps(method: InstallMethod, host: string, key: string, secret = 'sk_…'): InstallStep[] {
  switch (method) {
    case 'html':
      return [{ text: 'Paste this inside the <head> of every page. Pageviews are counted from then on, also in single-page apps.', file: 'index.html', code: `<script defer src="${host}/sdk.js" data-key="${key}"></script>` }];
    case 'react':
      return [
        { text: 'Get the package from this server and keep it in your repository, so your builds don’t depend on it.', file: 'Terminal', code: download('react', host) },
        {
          text: 'Wrap your app. It loads the script, counts pageviews and gives you useTraction() and useFeatureFlag().',
          file: 'main.tsx',
          code: `import { TractionProvider } from '@traction/react';

<TractionProvider host="${host}" apiKey="${key}">
  <App />
</TractionProvider>`,
        },
      ];
    case 'node':
      return [
        { text: 'Get the package from this server and keep it in your repository, so your builds don’t depend on it.', file: 'Terminal', code: download('node', host) },
        {
          text: 'Capture an event. The key below is secret: keep it on your server.',
          file: 'server.ts',
          code: `import { Traction } from '@traction/node';

const traction = new Traction({
  host: '${host}',
  apiKey: '${secret}',
});

traction.capture({
  distinctId: 'user_123',
  event: 'order_paid',
  properties: { total: 49 },
});`,
        },
      ];
    case 'go':
      return [
        { text: 'The Go SDK is one file with no dependencies. Add it to your project.', file: 'Terminal', code: `curl --create-dirs -o traction/traction.go ${host}/sdk/traction.go` },
        {
          text: 'Capture an event. The key below is secret: keep it on your server.',
          file: 'main.go',
          code: `client := traction.New(traction.Config{
	Host:   "${host}",
	APIKey: "${secret}",
})
defer client.Shutdown()

client.Capture("user_123", "order_paid", map[string]any{"total": 49})`,
        },
      ];
    case 'posthog':
      return [
        {
          text: 'Keep posthog-js and your capture calls. Change the key and the address, and the events come here.',
          file: 'posthog.ts',
          code: `posthog.init('${key}', {
  api_host: '${host}',
});`,
        },
      ];
    case 'agent':
      return [{ text: 'Give this to Claude Code, Cursor or another coding agent.', file: 'Prompt', code: agentPrompt(host, key) }];
  }
}

const download = (sdk: 'react' | 'node', host: string) =>
  `curl --create-dirs -o vendor/traction-${sdk}.tgz ${host}/sdk/${sdk}.tgz
npm install ./vendor/traction-${sdk}.tgz`;

function agentPrompt(host: string, key: string): string {
  return `Add Traction analytics to this project.

1. Load this script once on every page, inside <head>:
   <script defer src="${host}/sdk.js" data-key="${key}"></script>
   - Next.js App Router: app/layout.tsx, with next/script and strategy="afterInteractive"
   - Next.js Pages Router: pages/_document.tsx
   - Vite, Vue or plain HTML: index.html
   - Nuxt: app.head.script in nuxt.config
   - SvelteKit: src/app.html
   - Astro: the shared layout
   Skip this if a file already loads /sdk.js.
2. Pageviews need no code. Find the 3 to 5 actions that matter most in this
   product (sign up, first item created, payment) and record each where it
   succeeds: window.traction?.capture('signup_completed', { plan: 'pro' })
3. After sign-in, call window.traction?.identify(user.id, { email: user.email })
   and after sign-out, window.traction?.reset()

The key is public and can only write events. List the files you changed.`;
}

export const serverOrigin = () => window.location.origin;
export const canInstall = (p: Project | null): p is Project => Boolean(p && !p.is_demo);
