# @traction/node

Traction for Node.js 18+, Bun, Deno, Cloudflare Workers and Vercel Edge. No dependencies.

## Install

Your Traction server hands out the SDK that matches it. Keep the file in your repository, so your builds don't depend on the server:

```bash
curl --create-dirs -o vendor/traction-node.tgz https://analytics.example.com/sdk/node.tgz
npm install ./vendor/traction-node.tgz
```

## Quick Start

```ts
import { Traction } from '@traction/node';

export const traction = new Traction({
  apiKey: process.env.TRACTION_SECRET_KEY!, // sk_... (recommended) or pk_...
  host: 'https://analytics.example.com',
  flushAt: 20,
  flushIntervalMs: 5000,
});

// Track server-side product events
traction.capture({
  distinctId: 'user_123',
  event: 'subscription_created',
  properties: {
    plan: 'pro',
    amount_usd: 19,
  },
});

// Identify user traits
traction.identify({
  distinctId: 'user_123',
  properties: {
    email: 'engineer@acme.io',
    plan: 'pro',
  },
});

// Evaluate sub-millisecond feature flags
const enabled = await traction.isFeatureEnabled('new-billing-flow', 'user_123', {
  email: 'engineer@acme.io',
  plan: 'pro',
});

// Gracefully flush queued events before process exit
process.on('SIGTERM', async () => {
  await traction.shutdown();
  process.exit(0);
});
```

## Serverless & Edge Usage

In short-lived runtimes (Next.js Route Handlers, AWS Lambda, Cloudflare Workers), set `flushIntervalMs: 0` and call `await traction.flush()` before returning the response (or inside `waitUntil`):

```ts
const traction = new Traction({
  apiKey: process.env.TRACTION_SECRET_KEY!,
  host: process.env.TRACTION_HOST!,
  flushIntervalMs: 0,
});

export async function POST(req: Request) {
  traction.capture({
    distinctId: 'user_123',
    event: 'api_key_created',
    pathname: '/api/keys',
  });

  await traction.flush();
  return Response.json({ ok: true });
}
```

## Configuration Options

| Option | Type | Default | Description |
| --- | --- | --- | --- |
| `apiKey` | `string` | *(required)* | Project `secret_api_key` (`sk_...`) or `public_write_key` (`pk_...`) |
| `host` | `string` | *(required)* | Base URL of your Traction server |
| `flushAt` | `number` | `20` | Auto-flush batch size (max 500) |
| `flushIntervalMs` | `number` | `5000` | Auto-flush timer interval in ms (`0` disables timer) |
| `maxQueueSize` | `number` | `10000` | Maximum events buffered in memory |
| `maxRetries` | `number` | `3` | Retry count on 5xx, 429, or network failures |
| `retryDelayMs` | `number` | `250` | Base exponential backoff delay in ms |
| `timeoutMs` | `number` | `10000` | Per-request timeout in ms |
| `flagCacheTtlMs` | `number` | `0` | Optional in-memory TTL cache for flag evaluations |
| `disabled` | `boolean` | `false` | Disables all outbound requests (useful in tests) |
| `onError` | `(err) => void` | — | Callback for background flush errors |
