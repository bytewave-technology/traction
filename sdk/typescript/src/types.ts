export type EventProperties = Record<string, unknown>;

export interface TractionOptions {
  /**
   * Project Secret API Key (`sk_...`) or Public Write Key (`pk_...`).
   * Server-side applications should prefer `sk_...`.
   */
  apiKey: string;
  /**
   * Base URL of your Traction instance (e.g. `https://traction-5cda.dal.tryhangar.run`).
   */
  host: string;
  /**
   * Flush queued events automatically once this many events accumulate.
   * @default 20
   */
  flushAt?: number;
  /**
   * Flush queued events automatically on this interval in milliseconds.
   * Set to `0` to disable background interval flushing (e.g. serverless).
   * @default 5000
   */
  flushIntervalMs?: number;
  /**
   * Maximum queued events kept in memory before oldest events are dropped.
   * @default 10000
   */
  maxQueueSize?: number;
  /**
   * Maximum retry attempts on transient network / 5xx / 429 failures.
   * @default 3
   */
  maxRetries?: number;
  /**
   * Base retry delay in milliseconds (exponential backoff).
   * @default 250
   */
  retryDelayMs?: number;
  /**
   * Per-request HTTP timeout in milliseconds.
   * @default 10000
   */
  timeoutMs?: number;
  /**
   * Optional in-memory TTL cache for feature flag evaluations in milliseconds.
   * Set to `0` to always evaluate fresh against the server.
   * @default 0
   */
  flagCacheTtlMs?: number;
  /**
   * Enable zero-latency in-process Local Evaluation using `GET /ingest/flags/definitions`
   * (requires a secret `sk_...` API key) + real-time SSE streaming (`/ingest/flags/stream`).
   * @default false
   */
  enableLocalEvaluation?: boolean;
  /**
   * Polling fallback interval in milliseconds when local evaluation is enabled.
   * @default 60000
   */
  pollIntervalMs?: number;
  /**
   * Optional filesystem path (Node.js/Bun/Deno) to persist and reload flag definitions
   * as an atomic JSON snapshot for instant cold starts and offline resilience.
   */
  snapshotPath?: string;
  /**
   * Disable all network requests (useful in local development or tests).
   * @default false
   */
  disabled?: boolean;
  /**
   * Custom fetch implementation (defaults to global `fetch`).
   */
  fetch?: typeof globalThis.fetch;
  /**
   * Optional callback invoked when background flushes fail.
   */
  onError?: (error: TractionError) => void;
}

export interface CaptureInput {
  /** Unique user or entity identifier. */
  distinctId: string;
  /** Event name (e.g. `subscription_created`, `invoice_paid`). */
  event: string;
  /** Arbitrary JSON-serializable event properties. */
  properties?: EventProperties;
  /** Optional session identifier. */
  sessionId?: string;
  /** Optional full URL associated with the event. */
  url?: string;
  /** Optional URL pathname (e.g. `/api/checkout`). */
  pathname?: string;
  /** Optional referrer hostname or URL. */
  referrer?: string;
  utmSource?: string;
  utmMedium?: string;
  utmCampaign?: string;
  /** Optional event timestamp (defaults to `new Date()`). */
  timestamp?: Date | string;
}

export interface IdentifyInput {
  /** Unique user identifier. */
  distinctId: string;
  /** Traits / properties attached to the `$identify` event. */
  properties?: EventProperties;
  /** Optional session identifier. */
  sessionId?: string;
  /** Optional timestamp (defaults to `new Date()`). */
  timestamp?: Date | string;
}

export interface FlagEvaluationResult {
  flags: Record<string, boolean>;
  replayEnabled: boolean;
}

export class TractionError extends Error {
  readonly status?: number;
  readonly cause?: unknown;

  constructor(message: string, status?: number, cause?: unknown) {
    super(message);
    this.name = 'TractionError';
    this.status = status;
    this.cause = cause;
  }
}
