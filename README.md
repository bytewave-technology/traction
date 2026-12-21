# Traction

**Lightweight Product Analytics, Cookieless Web Analytics, Session Replay & Feature Flags — compiled into a single static Go binary.**

Traction is an open-source, cloud-ready alternative to PostHog designed for developers who want sub-millisecond feature flags, real-time event exploration, funnels, retention cohorts, and `rrweb` session replay without operating Kafka, ClickHouse, or Redis.

---

## Architecture Highlights

- **Single Pure-Go Binary (`CGO_ENABLED=0`):** Embeds the React 19 + Tailwind + shadcn/ui dashboard (`internal/webembed`) and the browser SDK (`/sdk.js`) directly inside the executable.
- **SQLite WAL + Async Batch Flusher:** Uses `modernc.org/sqlite` in WAL mode (`synchronous=NORMAL`, `foreign_keys=ON`, `busy_timeout=5000`, `cache_size=-64000`). Incoming events on `POST /ingest/batch` buffer in memory and flush in a single transaction every **2 seconds** or **500 events** (whichever comes first), with graceful drain on `SIGINT`/`SIGTERM`.
- **Pluggable Storage Interfaces (`internal/store`):** Clean `EventStore`, `MetadataStore`, and `ReplayStore` interfaces default to `MODE=standalone` (SQLite + compressed local replay files) and provide a seam for future `MODE=cloud` adapters (ClickHouse / Postgres / S3).
- **Sub-ms Feature Flags (`internal/flags`):** Evaluated from an in-memory `sync.RWMutex` cache with deterministic FNV-1a percentage rollouts and user property targeting (`equals`, `contains`, `ends_with`).
- **Cookieless by Default:** Daily rotating SHA-256 hash of `UTC Date + Project ID + IP + User-Agent` requires zero cookies or consent banners.
- **Multitenant + RBAC + Stripe Billing:** Strict `organization_id` / `project_id` isolation, 4 roles (`owner`, `admin`, `member`, `viewer`), monthly in-memory usage metering, and Stripe Checkout / Customer Portal / Webhook integration.

---

## Quick Start (Local Development)

### Prerequisites
- Go 1.23+
- Node.js 20+ and npm

### 1. Run Backend & Frontend in Dev Mode

Terminal 1 (Go API & Ingestion server on `:8080`):
```bash
PORT=8080 APP_ENV=development SELF_HOSTED=true go run ./cmd/traction
```

Terminal 2 (Vite dev server on `:5173`, proxies `/api`, `/ingest`, `/sdk.js`, `/healthz` to `:8080`):
```bash
cd web
npm install --legacy-peer-deps
npm run dev
```

Open `http://localhost:5173`.

### 2. Build Single Production Binary

```bash
make build
./bin/traction
```

Or run the automated test suite:
```bash
make test
# or: go test -v ./...
```

---

## Environment Variables

| Variable | Default | Description |
| --- | --- | --- |
| `PORT` | `8080` | HTTP server listen port |
| `MODE` | `standalone` | Storage backend (`standalone` SQLite/disk; `cloud` seam) |
| `DB_PATH` | `./data/analytics.db` | SQLite database file path |
| `REPLAY_DIR` | `./data/replays` | Directory for gzipped `rrweb` session replay streams |
| `SELF_HOSTED` | `true` | When `true`, disables monthly event/replay/project quotas |
| `APP_ENV` | `development` | `development` or `production` (enables `Secure` session cookies) |
| `APP_URL` | `http://localhost:8080` | Public base URL used for Stripe redirect URLs |
| `STRIPE_SECRET_KEY` | *(empty)* | Stripe secret key (optional; graceful fallback when unset) |
| `STRIPE_WEBHOOK_SECRET` | *(empty)* | Stripe webhook signing secret (`whsec_...`) |
| `STRIPE_PRICE_PRO_MONTHLY` | *(empty)* | Stripe Price ID for Pro Monthly (`$19/mo`) |
| `STRIPE_PRICE_PRO_YEARLY` | *(empty)* | Stripe Price ID for Pro Yearly (`$15/mo` billed annually) |
| `STRIPE_PRICE_TEAM_MONTHLY` | *(empty)* | Stripe Price ID for Team Monthly (`$49/mo`) |
| `STRIPE_PRICE_TEAM_YEARLY` | *(empty)* | Stripe Price ID for Team Yearly (`$39/mo` billed annually) |

---

## Configuring Stripe Webhooks

1. Create recurring prices in the Stripe Dashboard for **Pro** (`$19/mo`, `$180/yr`) and **Team** (`$49/mo`, `$468/yr`).
2. Set `SELF_HOSTED=false` and populate `STRIPE_SECRET_KEY`, `STRIPE_WEBHOOK_SECRET`, and `STRIPE_PRICE_*`.
3. For local webhook testing using the Stripe CLI:
   ```bash
   stripe listen --forward-to localhost:8080/api/webhooks/stripe
   ```
4. In production, point a Stripe Webhook endpoint to `https://your-domain/api/webhooks/stripe` subscribing to:
   - `checkout.session.completed`
   - `customer.subscription.created`
   - `customer.subscription.updated`
   - `customer.subscription.deleted`

---

## Deploying to Hangar (tryhangar.io) or Docker

Build and run the multi-stage container (final image < 30MB):

```bash
docker build -t traction:latest .
docker run -d \
  --name traction \
  -p 8080:8080 \
  -v traction_data:/data \
  -e APP_ENV=production \
  -e APP_URL=https://analytics.yourdomain.com \
  -e SELF_HOSTED=true \
  traction:latest
```

Verify health:
```bash
curl http://localhost:8080/healthz
```

---

## Embedded JavaScript SDK Usage

Add one script tag to your `<head>`:

```html
<script defer src="https://analytics.yourdomain.com/sdk.js" data-key="pk_..."></script>
```

JavaScript API (`window.traction`):

```js
// Identify a signed-in user with properties for feature flag targeting
window.traction.identify('usr_1234', {
  email: 'engineer@acme.io',
  plan: 'pro',
});

// Capture custom product events
window.traction.capture('checkout_completed', {
  plan: 'pro',
  amount_usd: 19,
});

// Evaluate cached feature flags (< 1ms)
if (window.traction.isFeatureEnabled('new-dashboard-v2')) {
  renderNewDashboard();
}
```

---

## TypeScript / Node.js Server SDK (`sdk/typescript`)

A zero-dependency server-side SDK (package name `traction`) is included in [`sdk/typescript`](./sdk/typescript) for Node.js 18+, Bun, Deno, and Edge runtimes:

```ts
import { Traction } from 'traction';

const traction = new Traction({
  apiKey: process.env.TRACTION_SECRET_KEY!, // sk_... or pk_...
  host: 'https://analytics.yourdomain.com',
});

traction.capture({
  distinctId: 'usr_1234',
  event: 'invoice_paid',
  properties: { amount_usd: 19 },
});

const enabled = await traction.isFeatureEnabled('new-billing', 'usr_1234');
await traction.shutdown();
```

---

## Using PostHog SDKs

Traction accepts what PostHog SDKs send, so an app already instrumented with `posthog-js`, `posthog-node` or another PostHog SDK only changes its host and key:

```ts
import { PostHog } from 'posthog-node';

const posthog = new PostHog(process.env.TRACTION_PUBLIC_KEY!, {
  host: 'https://analytics.yourdomain.com',
});
```

- Events: `POST /batch/`, `/capture/`, `/e/` and `/i/v0/e/`, plain, gzip or base64.
- Flags: `POST /decide/` and `/flags/`, answered from Traction's flags.
- `$groups`, `$groupidentify`, `$set`, `$set_once` and `$process_person_profile` work as in PostHog, so trends and funnels can count workspaces (or any group type, up to 5 per project).
