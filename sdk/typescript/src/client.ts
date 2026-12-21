import {
  CaptureInput,
  EventProperties,
  FlagEvaluationResult,
  IdentifyInput,
  TractionError,
  TractionOptions,
} from './types';
import {
  evaluateFlagLocal,
  resolvePropertyCohorts,
  type FeatureFlagDef,
  type FlagDefinitionsBundle,
  type LocalEvalResult,
} from './evaluator';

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
  private readonly enableLocalEvaluation: boolean;
  private readonly pollIntervalMs: number;
  private readonly snapshotPath?: string;
  private readonly disabled: boolean;
  private readonly fetchImpl: typeof globalThis.fetch;
  private readonly onError?: (error: TractionError) => void;

  private queue: WireEvent[] = [];
  private timer: ReturnType<typeof setTimeout> | null = null;
  private activeFlush: Promise<void> | null = null;
  private isShutdown = false;
  private flagCache = new Map<string, FlagCacheEntry>();
  private defs: FlagDefinitionsBundle | null = null;
  private defsMap: Record<string, FeatureFlagDef> = {};
  private defsEtag = '';
  private pollTimer: ReturnType<typeof setInterval> | null = null;
  private sseAbort: AbortController | null = null;
  private exposed = new Set<string>();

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
    this.enableLocalEvaluation = Boolean(options.enableLocalEvaluation);
    this.pollIntervalMs = Math.max(5000, options.pollIntervalMs ?? 60000);
    this.snapshotPath = options.snapshotPath;
    this.disabled = Boolean(options.disabled);
    this.fetchImpl = fetchFn;
    this.onError = options.onError;

    if (this.enableLocalEvaluation && !this.disabled) {
      void this.loadSnapshot().then(() => this.syncDefinitions());
      this.startLocalSync();
    }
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
   * Link an old anonymous ID to a known user ID.
   */
  alias(distinctId: string, aliasId: string): void {
    this.capture({ distinctId, event: '$create_alias', properties: { alias: aliasId } });
  }

  /**
   * Record B2B group/tenant traits (e.g., workspace, org, project).
   */
  group(groupType: string, groupKey: string, traits: EventProperties = {}): void {
    this.capture({
      distinctId: `group:${groupType}:${groupKey}`,
      event: '$groupidentify',
      properties: { $group_type: groupType, $group_key: groupKey, $group_set: traits },
    });
  }

  /**
   * Report a structured exception to Traction Error Tracking.
   */
  captureException(
    err: Error | string,
    opts?: { distinctId?: string; release?: string; activeFlags?: Record<string, unknown>; context?: EventProperties }
  ): void {
    if (this.disabled || this.isShutdown) return;
    const isErr = typeof err !== 'string';
    void this.postJSON('/ingest/error', {
      type: isErr ? err.name || 'Error' : 'Error',
      message: isErr ? err.message : err,
      stack_trace: isErr ? err.stack || '' : '',
      distinct_id: opts?.distinctId || '',
      release: opts?.release || '',
      active_flags: opts?.activeFlags || {},
      context: opts?.context || {},
    }).catch((e) => this.onError?.(e instanceof TractionError ? e : new TractionError(String(e))));
  }

  /**
   * Fetch raw flag definitions for local in-process evaluation (`sk_...` required).
   */
  async syncDefinitions(): Promise<void> {
    if (this.disabled || this.isShutdown) return;
    try {
      const headers: Record<string, string> = {
        'X-Traction-Key': this.apiKey,
        Authorization: `Bearer ${this.apiKey}`,
      };
      if (this.defsEtag) headers['If-None-Match'] = this.defsEtag;
      const res = await this.fetchImpl(`${this.host}/ingest/flags/definitions`, { headers });
      if (res.status === 304) return;
      if (!res.ok) return;
      const etag = res.headers.get('etag');
      if (etag) this.defsEtag = etag;
      const bundle = (await res.json()) as FlagDefinitionsBundle;
      this.applyBundle(bundle, etag);
      await this.saveSnapshot(bundle, etag ?? this.defsEtag);
    } catch {
      // Keep stale local definitions on transient failure (fail-safe).
    }
  }

  private applyBundle(bundle: FlagDefinitionsBundle, etag?: string | null): void {
    this.defs = bundle;
    if (etag) this.defsEtag = etag;
    const map: Record<string, FeatureFlagDef> = {};
    for (const f of bundle.flags || []) map[f.key] = f;
    this.defsMap = map;
  }

  private async loadSnapshot(): Promise<void> {
    if (!this.snapshotPath) return;
    try {
      const modName = 'node:fs/promises';
      const fs = (await import(/* @vite-ignore */ modName)) as { readFile: (p: string, e: string) => Promise<string> };
      const raw = await fs.readFile(this.snapshotPath, 'utf8');
      const parsed = JSON.parse(raw) as { etag?: string; bundle?: FlagDefinitionsBundle };
      if (parsed?.bundle && !this.defs) {
        this.applyBundle(parsed.bundle, parsed.etag);
      }
    } catch {
      // Snapshot missing or non-Node runtime — continue cleanly.
    }
  }

  private async saveSnapshot(bundle: FlagDefinitionsBundle, etag: string): Promise<void> {
    if (!this.snapshotPath) return;
    try {
      const modName = 'node:fs/promises';
      const pathMod = 'node:path';
      const fs = (await import(/* @vite-ignore */ modName)) as {
        mkdir: (p: string, o: { recursive: boolean }) => Promise<void>;
        writeFile: (p: string, d: string, e: string) => Promise<void>;
        rename: (a: string, b: string) => Promise<void>;
      };
      const path = (await import(/* @vite-ignore */ pathMod)) as { dirname: (p: string) => string };
      await fs.mkdir(path.dirname(this.snapshotPath), { recursive: true });
      const tmp = `${this.snapshotPath}.tmp`;
      await fs.writeFile(tmp, JSON.stringify({ etag, savedAt: new Date().toISOString(), bundle }), 'utf8');
      await fs.rename(tmp, this.snapshotPath);
    } catch {
      // Ignore write failures on read-only / Edge runtimes.
    }
  }

  /**
   * Evaluate a flag locally (~microseconds) when definitions are loaded, with automatic exposure tracking.
   */
  getFeatureFlagLocal(
    flagKey: string,
    distinctId: string,
    properties?: EventProperties,
    groups?: Record<string, EventProperties>,
    defaultValue: unknown = false,
    cohortIds?: Iterable<string>
  ): LocalEvalResult {
    const def = this.defsMap[flagKey];
    if (!def) {
      return { flagKey, enabled: Boolean(defaultValue), variant: String(defaultValue), value: defaultValue, reason: 'NOT_FOUND', version: 0 };
    }
    const cohorts = resolvePropertyCohorts(this.defs?.cohorts, distinctId, properties, groups);
    if (cohortIds) {
      for (const id of cohortIds) cohorts.add(id);
    }
    const res = evaluateFlagLocal(def, this.defsMap, this.defs?.segments || {}, distinctId, properties, groups, new Set(), cohorts);
    const expKey = `${distinctId}|${flagKey}|${res.variant}|${res.reason}`;
    if (!this.exposed.has(expKey)) {
      if (this.exposed.size > 50000) this.exposed.clear();
      this.exposed.add(expKey);
      this.capture({
        distinctId,
        event: '$feature_flag_called',
        properties: { $feature_flag: flagKey, $feature_flag_response: res.variant, $feature_flag_version: res.version, $feature_flag_reason: res.reason },
      });
    }
    return res;
  }

  private startLocalSync(): void {
    this.pollTimer = setInterval(() => {
      void this.syncDefinitions();
    }, this.pollIntervalMs);
    const maybe = this.pollTimer as unknown as { unref?: () => void };
    if (typeof maybe.unref === 'function') maybe.unref();
    void this.connectSSE();
  }

  private async connectSSE(): Promise<void> {
    if (this.isShutdown || this.disabled) return;
    const ctrl = new AbortController();
    this.sseAbort = ctrl;
    try {
      const res = await this.fetchImpl(`${this.host}/ingest/flags/stream`, {
        headers: { 'X-Traction-Key': this.apiKey, Authorization: `Bearer ${this.apiKey}` },
        signal: ctrl.signal,
      });
      if (!res.ok || !res.body) return;
      const reader = res.body.getReader();
      const decoder = new TextDecoder();
      let buf = '';
      while (!this.isShutdown) {
        const { done, value } = await reader.read();
        if (done) break;
        buf += decoder.decode(value, { stream: true });
        if (buf.includes('flag_update')) {
          buf = '';
          void this.syncDefinitions();
        }
      }
    } catch {
      // Fall back to polling; reconnect gently if still active.
    }
    if (!this.isShutdown) {
      const t = setTimeout(() => void this.connectSSE(), 5000);
      const maybe = t as unknown as { unref?: () => void };
      if (typeof maybe.unref === 'function') maybe.unref();
    }
  }

  /**
   * Evaluate all feature flags for a user on the server (or locally if definitions are synced).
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

    if (this.enableLocalEvaluation && this.defs) {
      const cohorts = resolvePropertyCohorts(this.defs.cohorts, distinctId.trim(), properties, {});
      const flags: Record<string, boolean> = {};
      for (const f of this.defs.flags || []) {
        const res = evaluateFlagLocal(f, this.defsMap, this.defs.segments || {}, distinctId.trim(), properties, {}, new Set(), cohorts);
        flags[f.key] = res.enabled;
      }
      return { flags, replayEnabled: Boolean(this.defs.replay_enabled) };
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
    if (this.pollTimer) {
      clearInterval(this.pollTimer);
      this.pollTimer = null;
    }
    this.sseAbort?.abort();
    this.sseAbort = null;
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
