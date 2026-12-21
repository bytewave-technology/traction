import {
  CaptureInput,
  EventProperties,
  FlagEvaluationResult,
  IdentifyInput,
  TractionError,
  TractionOptions,
} from './types';

interface WireEvent {
  event: string;
  distinct_id: string;
  session_id?: string;
  url?: string;
  pathname?: string;
  referrer?: string;
  utm_source?: string;
  utm_medium?: string;
  utm_campaign?: string;
  properties?: EventProperties;
  timestamp: string;
}

interface FlagCacheEntry {
  expiresAt: number;
  result: FlagEvaluationResult;
}

const MAX_BATCH_PER_REQUEST = 500;

export class Traction {
  private readonly apiKey: string;
  private readonly host: string;
  private readonly flushAt: number;
  private readonly flushIntervalMs: number;
  private readonly maxQueueSize: number;
  private readonly maxRetries: number;
  private readonly retryDelayMs: number;
  private readonly timeoutMs: number;
  private readonly flagCacheTtlMs: number;
  private readonly disabled: boolean;
  private readonly fetchImpl: typeof globalThis.fetch;
  private readonly onError?: (error: TractionError) => void;

  private queue: WireEvent[] = [];
  private timer: ReturnType<typeof setTimeout> | null = null;
  private activeFlush: Promise<void> | null = null;
  private isShutdown = false;
  private flagCache = new Map<string, FlagCacheEntry>();

  constructor(options: TractionOptions) {
    if (!options?.apiKey?.trim()) {
      throw new TractionError('Traction requires a non-empty `apiKey` (sk_... or pk_...).');
    }
    if (!options?.host?.trim()) {
      throw new TractionError('Traction requires a non-empty `host` URL.');
    }

    const fetchFn = options.fetch ?? globalThis.fetch;
    if (typeof fetchFn !== 'function') {
      throw new TractionError(
        'No global `fetch` found. Use Node.js 18+ or pass a custom `fetch` implementation.'
      );
    }

    this.apiKey = options.apiKey.trim();
    this.host = options.host.trim().replace(/\/+$/, '');
    this.flushAt = Math.max(1, Math.min(options.flushAt ?? 20, MAX_BATCH_PER_REQUEST));
    this.flushIntervalMs = Math.max(0, options.flushIntervalMs ?? 5000);
    this.maxQueueSize = Math.max(this.flushAt, options.maxQueueSize ?? 10000);
    this.maxRetries = Math.max(0, options.maxRetries ?? 3);
    this.retryDelayMs = Math.max(10, options.retryDelayMs ?? 250);
    this.timeoutMs = Math.max(500, options.timeoutMs ?? 10000);
    this.flagCacheTtlMs = Math.max(0, options.flagCacheTtlMs ?? 0);
    this.disabled = Boolean(options.disabled);
    this.fetchImpl = fetchFn;
    this.onError = options.onError;
  }

  /**
   * Queue a product or server-side event for batched ingestion.
   */
  capture(input: CaptureInput): void {
    if (this.disabled || this.isShutdown) return;
    if (!input.event?.trim()) {
      throw new TractionError('`event` name is required.');
    }
    if (!input.distinctId?.trim()) {
      throw new TractionError('`distinctId` is required.');
    }

    const ts =
      input.timestamp instanceof Date
        ? input.timestamp.toISOString()
        : typeof input.timestamp === 'string' && input.timestamp
          ? input.timestamp
          : new Date().toISOString();

    const wire: WireEvent = {
      event: input.event.trim(),
      distinct_id: input.distinctId.trim(),
      timestamp: ts,
    };

    if (input.sessionId) wire.session_id = input.sessionId;
    if (input.url) wire.url = input.url;
    if (input.pathname) wire.pathname = input.pathname;
    if (input.referrer) wire.referrer = input.referrer;
    if (input.utmSource) wire.utm_source = input.utmSource;
    if (input.utmMedium) wire.utm_medium = input.utmMedium;
    if (input.utmCampaign) wire.utm_campaign = input.utmCampaign;
    if (input.properties && Object.keys(input.properties).length > 0) {
      wire.properties = input.properties;
    }

    this.enqueue(wire);
  }

  /**
   * Record user traits with an `$identify` event.
   */
  identify(input: IdentifyInput): void {
    this.capture({
      distinctId: input.distinctId,
      event: '$identify',
      properties: input.properties,
      sessionId: input.sessionId,
      timestamp: input.timestamp,
    });
  }

  /**
   * Evaluate all feature flags for a user on the server.
   */
  async getAllFlags(
    distinctId: string,
    properties?: EventProperties
  ): Promise<FlagEvaluationResult> {
    if (this.disabled) {
      return { flags: {}, replayEnabled: false };
    }
    if (!distinctId?.trim()) {
      throw new TractionError('`distinctId` is required to evaluate feature flags.');
    }

    const cacheKey = this.flagCacheTtlMs > 0 ? makeFlagCacheKey(distinctId, properties) : '';
    if (cacheKey) {
      const cached = this.flagCache.get(cacheKey);
      if (cached && cached.expiresAt > Date.now()) {
        return {
          flags: { ...cached.result.flags },
          replayEnabled: cached.result.replayEnabled,
        };
      }
    }

    const data = await this.postJSON<{
      flags?: Record<string, boolean>;
      replay_enabled?: boolean;
    }>('/ingest/flags', {
      distinct_id: distinctId.trim(),
      properties: properties ?? {},
    });

    const result: FlagEvaluationResult = {
      flags: data.flags ?? {},
      replayEnabled: Boolean(data.replay_enabled),
    };

    if (cacheKey) {
      if (this.flagCache.size > 1000) {
        this.flagCache.clear();
      }
      this.flagCache.set(cacheKey, {
        expiresAt: Date.now() + this.flagCacheTtlMs,
        result,
      });
    }

    return {
      flags: { ...result.flags },
      replayEnabled: result.replayEnabled,
    };
  }

  /**
   * Evaluate a single feature flag for a user. Returns `false` if the flag does not exist.
   */
  async isFeatureEnabled(
    flagKey: string,
    distinctId: string,
    properties?: EventProperties
  ): Promise<boolean> {
    const res = await this.getAllFlags(distinctId, properties);
    return Boolean(res.flags[flagKey]);
  }

  /**
   * Number of events currently buffered in memory awaiting flush.
   */
  get pendingCount(): number {
    return this.queue.length;
  }

  /**
   * Immediately flush all buffered events to Traction.
   */
  async flush(): Promise<void> {
    this.clearTimer();
    if (this.disabled || this.queue.length === 0) {
      if (this.activeFlush) {
        await this.activeFlush;
      }
      return;
    }

    if (this.activeFlush) {
      await this.activeFlush;
      if (this.queue.length === 0) return;
    }

    const run = this.drainQueue();
    this.activeFlush = run;
    try {
      await run;
    } finally {
      if (this.activeFlush === run) {
        this.activeFlush = null;
      }
    }
  }

  /**
   * Flush all pending events, cancel background timers, and stop accepting new events.
   */
  async shutdown(): Promise<void> {
    this.isShutdown = true;
    this.clearTimer();
    await this.flush();
    this.flagCache.clear();
  }

  private enqueue(ev: WireEvent): void {
    if (this.queue.length >= this.maxQueueSize) {
      this.queue.shift();
    }
    this.queue.push(ev);

    if (this.queue.length >= this.flushAt) {
      this.triggerBackgroundFlush();
      return;
    }

    if (!this.timer && this.flushIntervalMs > 0) {
      this.timer = setTimeout(() => {
        this.timer = null;
        this.triggerBackgroundFlush();
      }, this.flushIntervalMs);
      // Prevent open timer from keeping Node.js process alive unnecessarily.
      const maybeTimer = this.timer as unknown as { unref?: () => void };
      if (typeof maybeTimer.unref === 'function') {
        maybeTimer.unref();
      }
    }
  }

  private triggerBackgroundFlush(): void {
    this.flush().catch((err) => {
      const tractionErr =
        err instanceof TractionError
          ? err
          : new TractionError('Background flush failed', undefined, err);
      this.onError?.(tractionErr);
    });
  }

  private async drainQueue(): Promise<void> {
    while (this.queue.length > 0) {
      const batch = this.queue.splice(0, MAX_BATCH_PER_REQUEST);
      try {
        await this.postJSON('/ingest/batch', { events: batch });
      } catch (err) {
        // Put batch back at the front if capacity permits so callers can retry or inspect on error.
        if (this.queue.length + batch.length <= this.maxQueueSize) {
          this.queue.unshift(...batch);
        }
        throw err;
      }
    }
  }

  private async postJSON<T = Record<string, unknown>>(
    path: string,
    payload: unknown
  ): Promise<T> {
    const url = `${this.host}${path}`;
    const body = JSON.stringify(payload);
    let lastError: TractionError | null = null;

    for (let attempt = 0; attempt <= this.maxRetries; attempt++) {
      const controller = new AbortController();
      const timeout = setTimeout(() => controller.abort(), this.timeoutMs);

      try {
        const res = await this.fetchImpl(url, {
          method: 'POST',
          headers: {
            'Content-Type': 'application/json',
            'X-Traction-Key': this.apiKey,
            Authorization: `Bearer ${this.apiKey}`,
          },
          body,
          signal: controller.signal,
        });

        clearTimeout(timeout);

        if (res.ok) {
          const text = await res.text();
          return (text ? JSON.parse(text) : {}) as T;
        }

        const errText = await res.text().catch(() => '');
        let errMsg = `Traction API error (${res.status})`;
        try {
          const parsed = JSON.parse(errText);
          if (parsed?.error) errMsg = `${errMsg}: ${parsed.error}`;
        } catch {
          if (errText) errMsg = `${errMsg}: ${errText}`;
        }

        lastError = new TractionError(errMsg, res.status);

        // Retry only on 429 or 5xx transient server errors; fail fast on 4xx client errors.
        const retryable = res.status === 429 || res.status >= 500;
        if (!retryable || attempt === this.maxRetries) {
          throw lastError;
        }
      } catch (err) {
        clearTimeout(timeout);
        if (err instanceof TractionError) {
          const retryable = err.status === 429 || (err.status !== undefined && err.status >= 500);
          if (!retryable || attempt === this.maxRetries) {
            throw err;
          }
          lastError = err;
        } else {
          lastError = new TractionError(
            err instanceof Error ? err.message : 'Network request failed',
            undefined,
            err
          );
          if (attempt === this.maxRetries) {
            throw lastError;
          }
        }
      }

      const backoff = this.retryDelayMs * Math.pow(2, attempt);
      await sleep(backoff);
    }

    throw lastError ?? new TractionError('Request failed after retries');
  }

  private clearTimer(): void {
    if (this.timer) {
      clearTimeout(this.timer);
      this.timer = null;
    }
  }
}

export function createTraction(options: TractionOptions): Traction {
  return new Traction(options);
}

function sleep(ms: number): Promise<void> {
  return new Promise((resolve) => setTimeout(resolve, ms));
}

function makeFlagCacheKey(distinctId: string, properties?: EventProperties): string {
  if (!properties || Object.keys(properties).length === 0) {
    return distinctId;
  }
  const sortedKeys = Object.keys(properties).sort();
  const normalized: Record<string, unknown> = {};
  for (const k of sortedKeys) {
    normalized[k] = properties[k];
  }
  return `${distinctId}|${JSON.stringify(normalized)}`;
}
