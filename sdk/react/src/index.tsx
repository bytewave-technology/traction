'use client';

import React, { createContext, useCallback, useContext, useEffect, useMemo, useRef, useState } from 'react';

export interface FlagDetail {
  enabled: boolean;
  variant: string;
  value: unknown;
  payload?: unknown;
  version?: number;
  reason?: string;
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
  /** `false` keeps clicks off even when the project has them on. */
  autocapture?: boolean;
  /** `false` keeps replays off even when the project has them on. */
  replay?: boolean;
  /**
   * The visitor's choice. Until it is `true`, only page views are sent, with
   * nothing kept in the browser. Leave it out when you ask nobody.
   */
  consent?: boolean;
  /** `false` when you send `$pageview` yourself. */
  capturePageviews?: boolean;
  /** `false` keeps the page's own errors out. */
  captureErrors?: boolean;
  /** Replays show the layout, never what the page says. */
  maskAllText?: boolean;
  /** URL parameters whose value is never sent, such as `token`. */
  maskParams?: string[];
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
  reset: () => void;
  setConsent: (granted: boolean) => void;
  register: (props: Record<string, unknown>) => void;
  opt_out_capturing: () => void;
  opt_in_capturing: () => void;
  onFeatureFlags: (cb: (flags: Record<string, boolean>, details: Record<string, FlagDetail>) => void) => () => void;
  captureException: (err: Error | string, ctx?: Record<string, unknown>) => void;
  reloadFlags: () => Promise<Record<string, boolean>>;
}

// Calls made before the script arrives wait here, so none is lost.
let loaded: BrowserTraction | null = null;
let waiting: ((t: BrowserTraction) => void)[] = [];

function withTraction(fn: (t: BrowserTraction) => void) {
  if (typeof window === 'undefined') return;
  if (loaded) fn(loaded);
  else if (waiting.length < 200) waiting.push(fn);
}

let loading: Promise<BrowserTraction> | null = null;

/** Gets the browser script from the server, unless the page already has it. */
function load(host: string): Promise<BrowserTraction> {
  const present = () => (window as unknown as { traction?: BrowserTraction }).traction;
  const now = present();
  if (now) return Promise.resolve(now);
  loading ??= new Promise((resolve, reject) => {
    const el = document.createElement('script');
    el.src = `${host}/sdk.js`;
    el.async = true;
    el.onload = () => {
      const t = present();
      if (t) resolve(t);
      else reject(new Error('Traction did not start'));
    };
    el.onerror = () => {
      loading = null;
      reject(new Error(`Traction could not load ${el.src}`));
    };
    document.head.appendChild(el);
  });
  return loading;
}

/**
 * Wraps your app: loads Traction from `host`, counts pageviews and gives the
 * hooks their flags. Pass `distinctId` once someone signs in; taking it away
 * signs them out. Pass what `bootstrapFromServer()` returned to have the flags
 * in the first paint.
 */
export function TractionProvider({
  apiKey,
  host,
  persistence = 'cookieless',
  autocapture,
  replay,
  consent,
  capturePageviews,
  captureErrors,
  maskAllText,
  maskParams,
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

  const identity = JSON.stringify([distinctId ?? null, userProps ?? null, groups ?? null]);
  const sentIdentity = useRef<string | null>(null);

  useEffect(() => {
    let live = true;
    let unsubscribe: (() => void) | undefined;
    load(cleanHost)
      .then((t) => {
        if (!live) return;
        t.init(apiKey, { host: cleanHost, persistence, autocapture, replay, consent, capturePageviews, captureErrors, maskAllText, maskParams, release, distinctId, userProps, groups, bootstrapFlags, bootstrapDetails });
        sentIdentity.current = identity;
        unsubscribe = t.onFeatureFlags((nextFlags, nextDetails) => {
          setFlags(nextFlags);
          setFlagDetails(nextDetails || {});
          setReady(true);
        });
        loaded = t;
        for (const fn of waiting.splice(0)) fn(t);
      })
      // Blocked or offline: the app goes on with the default of every flag.
      .catch(() => live && setReady(true));
    return () => {
      live = false;
      unsubscribe?.();
    };
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [apiKey, cleanHost]);

  // Before the identity below: without consent it would be ignored.
  useEffect(() => {
    if (consent !== undefined) withTraction((t) => t.setConsent(consent));
  }, [consent]);

  // Someone signed in or out, or their properties changed.
  useEffect(() => {
    if (sentIdentity.current === null || sentIdentity.current === identity) return;
    const [before] = JSON.parse(sentIdentity.current) as [string | null];
    sentIdentity.current = identity;
    withTraction((t) => {
      if (before && before !== distinctId) t.reset();
      for (const [type, traits] of Object.entries(groups ?? {})) {
        if (traits.group_key) t.group(type, String(traits.group_key), traits);
      }
      if (distinctId) t.identify(distinctId, userProps);
    });
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [identity]);

  const reloadFlags = useCallback(
    () => new Promise<void>((resolve) => withTraction((t) => void t.reloadFlags().then(() => resolve()))),
    []
  );

  const recordExposure = useCallback(
    (flagKey: string, response: unknown, version = 0, reason = '') => {
      const key = `${distinctId || 'anon'}|${flagKey}|${String(response)}|${reason}`;
      if (exposedRef.current.has(key)) return;
      exposedRef.current.add(key);
      withTraction((t) =>
        t.capture('$feature_flag_called', {
          $feature_flag: flagKey,
          $feature_flag_response: response,
          $feature_flag_version: version,
          $feature_flag_reason: reason || undefined,
        })
      );
    },
    [distinctId]
  );

  const isFeatureEnabled = useCallback(
    (flagKey: string, defaultValue = false) => {
      const d = flagDetails[flagKey];
      if (d) {
        recordExposure(flagKey, d.variant || d.enabled, d.version, d.reason);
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
        recordExposure(flagKey, d.variant || d.value, d.version, d.reason);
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
      capture: (e, p) => withTraction((t) => t.capture(e, p)),
      identify: (id, p) => withTraction((t) => t.identify(id, p)),
      alias: (a) => withTraction((t) => t.alias(a)),
      group: (type, key, traits) => withTraction((t) => t.group(type, key, traits)),
      reset: () => {
        withTraction((t) => t.reset());
        exposedRef.current.clear();
      },
      register: (p) => withTraction((t) => t.register(p)),
      optOut: () => withTraction((t) => t.opt_out_capturing()),
      optIn: () => withTraction((t) => t.opt_in_capturing()),
      captureException: (err, ctx) => withTraction((t) => t.captureException(err, ctx)),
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
