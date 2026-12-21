import React, { createContext, useCallback, useContext, useEffect, useMemo, useRef, useState } from 'react';

export interface FlagDetail {
  enabled: boolean;
  variant: string;
  value: unknown;
  payload?: unknown;
  version?: number;
  type?: string;
}

export interface TractionBootstrapData {
  bootstrapFlags: Record<string, boolean>;
  bootstrapDetails: Record<string, FlagDetail>;
}

export interface TractionProviderProps {
  apiKey: string;
  host: string;
  persistence?: 'cookieless' | 'localStorage';
  autocapture?: boolean;
  release?: string;
  distinctId?: string;
  userProps?: Record<string, unknown>;
  groups?: Record<string, Record<string, unknown>>;
  bootstrapFlags?: Record<string, boolean>;
  bootstrapDetails?: Record<string, FlagDetail>;
  children: React.ReactNode;
}

export interface TractionContextValue {
  ready: boolean;
  flags: Record<string, boolean>;
  flagDetails: Record<string, FlagDetail>;
  isFeatureEnabled: (flagKey: string, defaultValue?: boolean) => boolean;
  getFeatureFlag: <T = unknown>(flagKey: string, defaultValue?: T) => T;
  getFeatureFlagPayload: <T = unknown>(flagKey: string) => T | undefined;
  capture: (eventName: string, properties?: Record<string, unknown>) => void;
  identify: (distinctId: string, properties?: Record<string, unknown>) => void;
  alias: (newAlias: string) => void;
  group: (groupType: string, groupKey: string, traits?: Record<string, unknown>) => void;
  reset: () => void;
  register: (props: Record<string, unknown>) => void;
  optOut: () => void;
  optIn: () => void;
  captureException: (err: Error | string, context?: Record<string, unknown>) => void;
  reloadFlags: () => Promise<void>;
}

const TractionContext = createContext<TractionContextValue | null>(null);

interface BrowserTraction {
  init: (apiKey: string, opts?: Record<string, unknown>) => void;
  capture: (name: string, props?: Record<string, unknown>) => void;
  identify: (id: string, props?: Record<string, unknown>) => void;
  alias: (aliasId: string) => void;
  group: (type: string, key: string, traits?: Record<string, unknown>) => void;
  reset?: () => void;
  register?: (props: Record<string, unknown>) => void;
  opt_out_capturing?: () => void;
  opt_in_capturing?: () => void;
  onFeatureFlags?: (cb: (flags: Record<string, boolean>, details: Record<string, FlagDetail>) => void) => () => void;
  captureException: (err: Error | string, ctx?: Record<string, unknown>) => void;
  reloadFlags: () => Promise<Record<string, boolean>>;
  getFlags: () => Record<string, boolean>;
}

function getWinTraction(): BrowserTraction | undefined {
  if (typeof window === 'undefined') return undefined;
  return (window as unknown as { traction?: BrowserTraction }).traction;
}

/**
 * TractionProvider wraps your React or Next.js application.
 * Pass `bootstrapFlags` and `bootstrapDetails` from `bootstrapFromServer()`
 * to eliminate layout flicker on first paint.
 */
export function TractionProvider({
  apiKey,
  host,
  persistence = 'cookieless',
  autocapture = false,
  release,
  distinctId,
  userProps,
  groups,
  bootstrapFlags,
  bootstrapDetails,
  children,
}: TractionProviderProps) {
  const [flags, setFlags] = useState<Record<string, boolean>>(bootstrapFlags || {});
  const [flagDetails, setFlagDetails] = useState<Record<string, FlagDetail>>(bootstrapDetails || {});
  const [ready, setReady] = useState(Boolean(bootstrapFlags || bootstrapDetails));
  const exposedRef = useRef<Set<string>>(new Set());
  const cleanHost = useMemo(() => host.replace(/\/+$/, ''), [host]);

  const reloadFlags = useCallback(async () => {
    try {
      const res = await fetch(`${cleanHost}/ingest/flags`, {
        method: 'POST',
        headers: { 'Content-Type': 'application/json', 'X-Traction-Key': apiKey },
        body: JSON.stringify({
          public_write_key: apiKey,
          distinct_id: distinctId || '',
          properties: userProps || {},
          groups: groups || {},
        }),
        credentials: 'omit',
      });
      if (!res.ok) return;
      const data = (await res.json()) as {
        flags?: Record<string, boolean>;
        flag_details?: Record<string, FlagDetail>;
      };
      if (data.flags) setFlags(data.flags);
      if (data.flag_details) setFlagDetails(data.flag_details);
    } finally {
      setReady(true);
    }
  }, [cleanHost, apiKey, distinctId, userProps, groups]);

  useEffect(() => {
    const wt = getWinTraction();
    if (wt) {
      let unsub: (() => void) | undefined;
      if (typeof wt.onFeatureFlags === 'function') {
        unsub = wt.onFeatureFlags((nextFlags, nextDetails) => {
          setFlags(nextFlags);
          setFlagDetails(nextDetails || {});
          setReady(true);
        });
      }
      // Single /ingest/flags call: wt.init triggers reloadFlags and notifies onFeatureFlags.
      wt.init(apiKey, {
        host: cleanHost,
        persistence,
        autocapture,
        release,
        bootstrapFlags,
        bootstrapDetails,
      });
      if (typeof wt.onFeatureFlags !== 'function') {
        void reloadFlags();
      }
      return () => {
        unsub?.();
      };
    }
    void reloadFlags();
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [apiKey, cleanHost]);

  const recordExposure = useCallback(
    (flagKey: string, response: unknown, version = 0) => {
      const key = `${distinctId || 'anon'}|${flagKey}|${String(response)}`;
      if (exposedRef.current.has(key)) return;
      exposedRef.current.add(key);
      getWinTraction()?.capture('$feature_flag_called', {
        $feature_flag: flagKey,
        $feature_flag_response: response,
        $feature_flag_version: version,
      });
    },
    [distinctId]
  );

  const isFeatureEnabled = useCallback(
    (flagKey: string, defaultValue = false) => {
      const d = flagDetails[flagKey];
      if (d) {
        recordExposure(flagKey, d.variant || d.enabled, d.version);
        return Boolean(d.enabled);
      }
      if (Object.prototype.hasOwnProperty.call(flags, flagKey)) {
        recordExposure(flagKey, flags[flagKey]);
        return Boolean(flags[flagKey]);
      }
      return defaultValue;
    },
    [flags, flagDetails, recordExposure]
  );

  const getFeatureFlag = useCallback(
    <T = unknown,>(flagKey: string, defaultValue?: T): T => {
      const d = flagDetails[flagKey];
      if (d) {
        recordExposure(flagKey, d.variant || d.value, d.version);
        return (d.value !== undefined && d.value !== null ? d.value : d.variant) as T;
      }
      if (Object.prototype.hasOwnProperty.call(flags, flagKey)) {
        recordExposure(flagKey, flags[flagKey]);
        return flags[flagKey] as unknown as T;
      }
      return defaultValue as T;
    },
    [flags, flagDetails, recordExposure]
  );

  const getFeatureFlagPayload = useCallback(
    <T = unknown,>(flagKey: string): T | undefined => flagDetails[flagKey]?.payload as T | undefined,
    [flagDetails]
  );

  const value = useMemo<TractionContextValue>(
    () => ({
      ready,
      flags,
      flagDetails,
      isFeatureEnabled,
      getFeatureFlag,
      getFeatureFlagPayload,
      capture: (e, p) => getWinTraction()?.capture(e, p),
      identify: (id, p) => getWinTraction()?.identify(id, p),
      alias: (a) => getWinTraction()?.alias(a),
      group: (t, k, tr) => getWinTraction()?.group(t, k, tr),
      reset: () => {
        getWinTraction()?.reset?.();
        exposedRef.current.clear();
      },
      register: (p) => getWinTraction()?.register?.(p),
      optOut: () => getWinTraction()?.opt_out_capturing?.(),
      optIn: () => getWinTraction()?.opt_in_capturing?.(),
      captureException: (err, ctx) => getWinTraction()?.captureException(err, ctx),
      reloadFlags,
    }),
    [ready, flags, flagDetails, isFeatureEnabled, getFeatureFlag, getFeatureFlagPayload, reloadFlags]
  );

  return <TractionContext.Provider value={value}>{children}</TractionContext.Provider>;
}

export function useTraction(): TractionContextValue {
  const ctx = useContext(TractionContext);
  if (!ctx) throw new Error('useTraction must be used inside <TractionProvider>');
  return ctx;
}

export function useFeatureFlag(flagKey: string, defaultValue = false): boolean {
  const { isFeatureEnabled } = useTraction();
  return isFeatureEnabled(flagKey, defaultValue);
}

export function useFeatureFlagVariant<T = unknown>(flagKey: string, defaultValue?: T): T {
  const { getFeatureFlag } = useTraction();
  return getFeatureFlag<T>(flagKey, defaultValue);
}

export function useFeatureFlagPayload<T = unknown>(flagKey: string): T | undefined {
  const { getFeatureFlagPayload } = useTraction();
  return getFeatureFlagPayload<T>(flagKey);
}

export interface FeatureGateProps {
  flag: string;
  /** Optional variant key match for multivariate flags (e.g. "treatment"). */
  variant?: string;
  fallback?: React.ReactNode;
  children: React.ReactNode;
}

/**
 * Declarative feature flag gate:
 * `<FeatureGate flag="new-checkout" fallback={<OldCheckout />}><NewCheckout /></FeatureGate>`
 */
export function FeatureGate({ flag, variant, fallback = null, children }: FeatureGateProps) {
  const { ready, flagDetails, flags, isFeatureEnabled, getFeatureFlag } = useTraction();
  const hasFlag = Boolean(flagDetails[flag] || Object.prototype.hasOwnProperty.call(flags, flag));
  useEffect(() => {
    if (variant !== undefined && hasFlag) {
      // Record exposure once when matching multivariate variants.
      getFeatureFlag(flag);
    }
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [flag, variant, ready, hasFlag]);
  if (variant !== undefined) {
    const d = flagDetails[flag];
    const ok = d ? d.variant === variant : false;
    return <>{ok ? children : fallback}</>;
  }
  return <>{isFeatureEnabled(flag, false) ? children : fallback}</>;
}

/**
 * Server-side helper (Next.js App Router / SSR / Remix) to pre-evaluate flags
 * and pass `{ bootstrapFlags, bootstrapDetails }` into `<TractionProvider>`.
 */
export async function bootstrapFromServer(opts: {
  apiKey: string;
  host: string;
  distinctId: string;
  properties?: Record<string, unknown>;
  groups?: Record<string, Record<string, unknown>>;
}): Promise<TractionBootstrapData> {
  const url = `${opts.host.replace(/\/+$/, '')}/ingest/flags`;
  try {
    const res = await fetch(url, {
      method: 'POST',
      headers: { 'Content-Type': 'application/json', 'X-Traction-Key': opts.apiKey },
      body: JSON.stringify({
        public_write_key: opts.apiKey,
        distinct_id: opts.distinctId,
        properties: opts.properties || {},
        groups: opts.groups || {},
      }),
    });
    if (!res.ok) return { bootstrapFlags: {}, bootstrapDetails: {} };
    const data = (await res.json()) as {
      flags?: Record<string, boolean>;
      flag_details?: Record<string, FlagDetail>;
    };
    return {
      bootstrapFlags: data.flags || {},
      bootstrapDetails: data.flag_details || {},
    };
  } catch {
    return { bootstrapFlags: {}, bootstrapDetails: {} };
  }
}
