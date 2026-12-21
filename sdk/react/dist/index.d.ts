import React from 'react';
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
    captureException: (err: Error | string, context?: Record<string, unknown>) => void;
    reloadFlags: () => Promise<void>;
}
/**
 * TractionProvider wraps your React or Next.js application.
 * Pass `bootstrapFlags` and `bootstrapDetails` from `bootstrapFromServer()`
 * to eliminate layout flicker on first paint.
 */
export declare function TractionProvider({ apiKey, host, persistence, autocapture, release, distinctId, userProps, groups, bootstrapFlags, bootstrapDetails, children, }: TractionProviderProps): React.JSX.Element;
export declare function useTraction(): TractionContextValue;
export declare function useFeatureFlag(flagKey: string, defaultValue?: boolean): boolean;
export declare function useFeatureFlagVariant<T = unknown>(flagKey: string, defaultValue?: T): T;
export declare function useFeatureFlagPayload<T = unknown>(flagKey: string): T | undefined;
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
export declare function FeatureGate({ flag, variant, fallback, children }: FeatureGateProps): React.JSX.Element;
/**
 * Server-side helper (Next.js App Router / SSR / Remix) to pre-evaluate flags
 * and pass `{ bootstrapFlags, bootstrapDetails }` into `<TractionProvider>`.
 */
export declare function bootstrapFromServer(opts: {
    apiKey: string;
    host: string;
    distinctId: string;
    properties?: Record<string, unknown>;
    groups?: Record<string, Record<string, unknown>>;
}): Promise<TractionBootstrapData>;
