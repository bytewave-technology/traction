import type { FlagDetail, TractionBootstrapData } from './index';

/**
 * Works out a person's flags on the server (Next.js, Remix), so the first paint
 * already has them. Spread the result into `<TractionProvider>`.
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
