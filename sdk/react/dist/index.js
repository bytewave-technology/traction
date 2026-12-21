import { jsx as _jsx, Fragment as _Fragment } from "react/jsx-runtime";
import { createContext, useCallback, useContext, useEffect, useMemo, useRef, useState } from 'react';
const TractionContext = createContext(null);
function getWinTraction() {
    if (typeof window === 'undefined')
        return undefined;
    return window.traction;
}
/**
 * TractionProvider wraps your React or Next.js application.
 * Pass `bootstrapFlags` and `bootstrapDetails` from `bootstrapFromServer()`
 * to eliminate layout flicker on first paint.
 */
export function TractionProvider({ apiKey, host, persistence = 'cookieless', autocapture = false, release, distinctId, userProps, groups, bootstrapFlags, bootstrapDetails, children, }) {
    const [flags, setFlags] = useState(bootstrapFlags || {});
    const [flagDetails, setFlagDetails] = useState(bootstrapDetails || {});
    const [ready, setReady] = useState(Boolean(bootstrapFlags || bootstrapDetails));
    const exposedRef = useRef(new Set());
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
            if (!res.ok)
                return;
            const data = (await res.json());
            if (data.flags)
                setFlags(data.flags);
            if (data.flag_details)
                setFlagDetails(data.flag_details);
        }
        finally {
            setReady(true);
        }
    }, [cleanHost, apiKey, distinctId, userProps, groups]);
    useEffect(() => {
        const wt = getWinTraction();
        if (wt) {
            wt.init(apiKey, {
                host: cleanHost,
                persistence,
                autocapture,
                release,
                bootstrapFlags,
                bootstrapDetails,
            });
        }
        void reloadFlags();
        // eslint-disable-next-line react-hooks/exhaustive-deps
    }, [apiKey, cleanHost]);
    const recordExposure = useCallback((flagKey, response, version = 0) => {
        const key = `${distinctId || 'anon'}|${flagKey}|${String(response)}`;
        if (exposedRef.current.has(key))
            return;
        exposedRef.current.add(key);
        getWinTraction()?.capture('$feature_flag_called', {
            $feature_flag: flagKey,
            $feature_flag_response: response,
            $feature_flag_version: version,
        });
    }, [distinctId]);
    const isFeatureEnabled = useCallback((flagKey, defaultValue = false) => {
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
    }, [flags, flagDetails, recordExposure]);
    const getFeatureFlag = useCallback((flagKey, defaultValue) => {
        const d = flagDetails[flagKey];
        if (d) {
            recordExposure(flagKey, d.variant || d.value, d.version);
            return (d.value !== undefined && d.value !== null ? d.value : d.variant);
        }
        if (Object.prototype.hasOwnProperty.call(flags, flagKey)) {
            recordExposure(flagKey, flags[flagKey]);
            return flags[flagKey];
        }
        return defaultValue;
    }, [flags, flagDetails, recordExposure]);
    const getFeatureFlagPayload = useCallback((flagKey) => flagDetails[flagKey]?.payload, [flagDetails]);
    const value = useMemo(() => ({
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
        captureException: (err, ctx) => getWinTraction()?.captureException(err, ctx),
        reloadFlags,
    }), [ready, flags, flagDetails, isFeatureEnabled, getFeatureFlag, getFeatureFlagPayload, reloadFlags]);
    return _jsx(TractionContext.Provider, { value: value, children: children });
}
export function useTraction() {
    const ctx = useContext(TractionContext);
    if (!ctx)
        throw new Error('useTraction must be used inside <TractionProvider>');
    return ctx;
}
export function useFeatureFlag(flagKey, defaultValue = false) {
    const { isFeatureEnabled } = useTraction();
    return isFeatureEnabled(flagKey, defaultValue);
}
export function useFeatureFlagVariant(flagKey, defaultValue) {
    const { getFeatureFlag } = useTraction();
    return getFeatureFlag(flagKey, defaultValue);
}
export function useFeatureFlagPayload(flagKey) {
    const { getFeatureFlagPayload } = useTraction();
    return getFeatureFlagPayload(flagKey);
}
/**
 * Declarative feature flag gate:
 * `<FeatureGate flag="new-checkout" fallback={<OldCheckout />}><NewCheckout /></FeatureGate>`
 */
export function FeatureGate({ flag, variant, fallback = null, children }) {
    const { flagDetails, isFeatureEnabled } = useTraction();
    if (variant !== undefined) {
        const d = flagDetails[flag];
        const ok = d ? d.variant === variant : false;
        return _jsx(_Fragment, { children: ok ? children : fallback });
    }
    return _jsx(_Fragment, { children: isFeatureEnabled(flag, false) ? children : fallback });
}
/**
 * Server-side helper (Next.js App Router / SSR / Remix) to pre-evaluate flags
 * and pass `{ bootstrapFlags, bootstrapDetails }` into `<TractionProvider>`.
 */
export async function bootstrapFromServer(opts) {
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
        if (!res.ok)
            return { bootstrapFlags: {}, bootstrapDetails: {} };
        const data = (await res.json());
        return {
            bootstrapFlags: data.flags || {},
            bootstrapDetails: data.flag_details || {},
        };
    }
    catch {
        return { bootstrapFlags: {}, bootstrapDetails: {} };
    }
}
