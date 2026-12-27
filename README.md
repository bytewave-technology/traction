# Traction

Product analytics, session replay, feature flags, experiments, surveys and error tracking in one program of about 16 MB. It keeps its data in SQLite, so there is no Kafka, ClickHouse or Redis to run.

## See it with sample data

With Docker:

```bash
docker build -t traction .
docker run --rm -p 8080:8080 traction demo
```

From the source, with Go 1.26 and Node 20 or later:

```bash
make build
./bin/traction demo
```

Open the address it prints. The sample project is a small notes app with two months of visits, flags, an experiment, replays and errors. It lives in a temporary folder and is gone when you stop it.

## Run it

```bash
docker run -d --name traction \
  -p 8080:8080 \
  -v traction_data:/data \
  -e APP_URL=https://analytics.example.com \
  traction
```

Put it behind HTTPS: outside of localhost, browsers only keep you signed in over HTTPS. Then open it, create your account, and the setup page gives you the code to add to your app and shows the first event arriving. `GET /healthz` answers while the server is up.

## Send events

The setup page has these with your address and key filled in. The server hands out its own SDKs, so they always match its version.

**Browser**

```html
<script defer src="https://analytics.example.com/sdk.js" data-key="pk_..."></script>
```

```js
traction.identify('user_123', { plan: 'pro' });
traction.capture('order_paid', { total: 49 });
if (traction.isFeatureEnabled('new-editor')) { /* ... */ }
```

Asking for consent? Start with `data-consent="false"`: only page views are sent, and nothing is kept in the browser. Call `traction.setConsent(true)` once the visitor agrees, or on every page if they already have, and `traction.setConsent(false)` when they change their mind.

| Attribute | What it does |
| --- | --- |
| `data-pageviews="false"` | You send `$pageview` yourself |
| `data-autocapture="false"`, `data-replay="false"` | Off here, even when on in the project's settings |
| `data-errors="false"` | Leaves out the page's own errors |
| `data-mask-text="true"` | Replays show the layout, never what the page says |
| `data-mask-params="token,code"` | The value of these URL parameters is never sent |

**React and Next.js** ([more](./sdk/react/README.md))

```bash
curl --create-dirs -o vendor/traction-react.tgz https://analytics.example.com/sdk/react.tgz
npm install ./vendor/traction-react.tgz
```

**Node, Bun, Deno and edge runtimes** ([more](./sdk/typescript/README.md))

```bash
curl --create-dirs -o vendor/traction-node.tgz https://analytics.example.com/sdk/node.tgz
npm install ./vendor/traction-node.tgz
```

**Go**: one file with no dependencies.

```bash
curl --create-dirs -o traction/traction.go https://analytics.example.com/sdk/traction.go
```

## Use it from an AI agent

Traction is also an MCP server, at `/mcp`. Claude, Cursor, VS Code, Codex and others can query the data, launch flags, run experiments, fix errors and change settings, with 106 tools.

```bash
claude mcp add --transport http traction https://YOUR_TRACTION/mcp -s user
```

Then type `/mcp` in Claude Code to sign in. **Settings, AI agents** has the steps for the other apps, and makes tokens for scripts and CI.

**What an agent may do.** You choose when you connect it: read only, read and create, full access, or a level for each part of the product, in all projects or only some. It works as you and never beyond your role, which is checked at each call.

- Changing a flag in production is its own permission, also when the change comes through a cohort or an experiment.
- What can't be undone is asked about first. An app that can show the question asks you itself. In the others the agent has to repeat the call with a code that works once, so set the app to ask before it runs those tools.
- Owners and admins can hold everyone's agents to reading, or turn them off.
- Every call is recorded for 90 days: who, which agent, what and with which result.

**Limit one connection** by adding to the address, or with the header:

| Address | Header | |
|---|---|---|
| `?readonly=true` | `X-Traction-Read-Only` | Only tools that read |
| `?toolsets=flags,experiments` | `X-Traction-Toolsets` | Only some groups of tools |
| `?tools=query_trends,list_flags` | `X-Traction-Tools` | Only these tools |
| `?project=prj_…` | `X-Traction-Project` | Only this project |
| `?mode=compact` | `X-Traction-Mode` | A few tools that find and run the others, for apps that slow down with many |

`APP_URL` has to be the address people open, with HTTPS outside your own computer: signing in depends on it.

## Coming from PostHog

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

## Work on Traction

```bash
cd web && npm install --legacy-peer-deps && cd ..
make demo          # the server with sample data, on :8080
make dev-frontend  # the dashboard with live reload, on :5173
```

Open `http://localhost:5173/demo` to be signed in to the sample project. `make test` runs every test, and `make build` makes the single program in `bin/`.

| Where | What |
| --- | --- |
| `cmd/traction` | The program's entry point |
| `internal/ingest` | Takes events, flags requests, replays and errors |
| `internal/server` | The dashboard's API |
| `internal/store` | Storage: SQLite, and replays as compressed files |
| `internal/flags`, `internal/stats` | Flag rules and the statistics of experiments |
| `internal/demo` | The sample project |
| `internal/sdk` | The browser script |
| `sdk/` | The React, Node and Go SDKs |
| `web/` | The dashboard (React, Vite, Tailwind) |

## Settings

| Variable | Default | Description |
| --- | --- | --- |
| `PORT` | `8080` | HTTP server listen port |
| `MODE` | `standalone` | Storage backend (`standalone` SQLite/disk; `cloud` seam) |
| `DB_PATH` | `./data/analytics.db` | SQLite database file path |
| `REPLAY_DIR` | `./data/replays` | Directory for gzipped `rrweb` session replay streams |
| `SELF_HOSTED` | `true` | When `true`, disables monthly event/replay/project quotas |
| `APP_ENV` | `development` | `development` or `production` (enables `Secure` session cookies) |
| `APP_URL` | `http://localhost:8080` | Public base URL used for Stripe redirect URLs |
| `RETENTION_DAYS` | `180` | Events and replays older than this are deleted; `0` keeps everything |
| `BACKUP_DIR` | `backups`, next to the database | Where backups made from the settings are written |
| `PROXY_TARGET_DOMAIN` | the host of `APP_URL` | The name that custom domains point to |
| `STRIPE_SECRET_KEY` | *(empty)* | Stripe secret key (optional; graceful fallback when unset) |
| `STRIPE_WEBHOOK_SECRET` | *(empty)* | Stripe webhook signing secret (`whsec_...`) |
| `STRIPE_PRICE_PRO_MONTHLY` | *(empty)* | Stripe Price ID for Pro Monthly (`$19/mo`) |
| `STRIPE_PRICE_PRO_YEARLY` | *(empty)* | Stripe Price ID for Pro Yearly (`$15/mo` billed annually) |
| `STRIPE_PRICE_TEAM_MONTHLY` | *(empty)* | Stripe Price ID for Team Monthly (`$49/mo`) |
| `STRIPE_PRICE_TEAM_YEARLY` | *(empty)* | Stripe Price ID for Team Yearly (`$39/mo` billed annually) |

## Charging for it with Stripe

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
