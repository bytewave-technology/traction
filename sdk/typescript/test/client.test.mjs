import test from 'node:test';
import assert from 'node:assert/strict';
import { Traction, TractionError, createTraction } from '../dist/index.js';

test('batches events by flushAt and sends Authorization + X-Traction-Key headers', async () => {
  const requests = [];
  const mockFetch = async (url, init) => {
    requests.push({
      url: String(url),
      headers: init.headers,
      body: JSON.parse(String(init.body)),
    });
    return new Response(JSON.stringify({ status: 'queued', accepted: 2 }), { status: 202 });
  };

  const client = createTraction({
    apiKey: 'sk_live_test123',
    host: 'https://traction.example.com/',
    flushAt: 2,
    flushIntervalMs: 60000,
    fetch: mockFetch,
  });

  client.capture({
    distinctId: 'usr_1',
    event: 'invoice_paid',
    properties: { amount: 49, currency: 'USD' },
  });
  assert.equal(client.pendingCount, 1);

  client.identify({
    distinctId: 'usr_1',
    properties: { email: 'ada@acme.io', plan: 'team' },
  });

  // flushAt=2 triggers async flush; await flush() to synchronize.
  await client.flush();

  assert.equal(requests.length, 1);
  assert.equal(requests[0].url, 'https://traction.example.com/ingest/batch');
  assert.equal(requests[0].headers['X-Traction-Key'], 'sk_live_test123');
  assert.equal(requests[0].headers.Authorization, 'Bearer sk_live_test123');
  assert.equal(requests[0].body.events.length, 2);
  assert.equal(requests[0].body.events[0].event, 'invoice_paid');
  assert.equal(requests[0].body.events[1].event, '$identify');
  assert.equal(client.pendingCount, 0);

  await client.shutdown();
});

test('retries on 5xx errors and does not retry on 401 unauthorized', async () => {
  let attempts = 0;
  const flakyFetch = async () => {
    attempts++;
    if (attempts < 3) {
      return new Response(JSON.stringify({ error: 'temporary overload' }), { status: 503 });
    }
    return new Response(JSON.stringify({ status: 'queued', accepted: 1 }), { status: 202 });
  };

  const client = new Traction({
    apiKey: 'sk_retry',
    host: 'https://traction.example.com',
    flushAt: 10,
    flushIntervalMs: 0,
    maxRetries: 3,
    retryDelayMs: 10,
    fetch: flakyFetch,
  });

  client.capture({ distinctId: 'u1', event: 'job_completed' });
  await client.flush();
  assert.equal(attempts, 3);
  await client.shutdown();

  let authAttempts = 0;
  const unauthFetch = async () => {
    authAttempts++;
    return new Response(JSON.stringify({ error: 'invalid key' }), { status: 401 });
  };
  const badClient = new Traction({
    apiKey: 'sk_invalid',
    host: 'https://traction.example.com',
    flushAt: 10,
    flushIntervalMs: 0,
    maxRetries: 3,
    retryDelayMs: 10,
    fetch: unauthFetch,
  });
  badClient.capture({ distinctId: 'u1', event: 'nope' });
  await assert.rejects(() => badClient.flush(), (err) => {
    assert(err instanceof TractionError);
    assert.equal(err.status, 401);
    return true;
  });
  assert.equal(authAttempts, 1);
});

test('evaluates server-side feature flags with optional TTL cache', async () => {
  let flagCalls = 0;
  const mockFetch = async (url, init) => {
    flagCalls++;
    assert.equal(String(url), 'https://traction.example.com/ingest/flags');
    const body = JSON.parse(String(init.body));
    assert.equal(body.distinct_id, 'usr_42');
    assert.equal(body.properties.plan, 'pro');
    return new Response(
      JSON.stringify({
        flags: { 'ai-copilot': true, 'legacy-export': false },
        replay_enabled: true,
      }),
      { status: 200 }
    );
  };

  const client = new Traction({
    apiKey: 'sk_flags',
    host: 'https://traction.example.com',
    flagCacheTtlMs: 5000,
    fetch: mockFetch,
  });

  const enabled = await client.isFeatureEnabled('ai-copilot', 'usr_42', { plan: 'pro' });
  assert.equal(enabled, true);

  // Second call hits TTL cache
  const all = await client.getAllFlags('usr_42', { plan: 'pro' });
  assert.equal(all.flags['legacy-export'], false);
  assert.equal(all.replayEnabled, true);
  assert.equal(flagCalls, 1);

  await client.shutdown();
});

test('shutdown flushes buffered events and ignores subsequent captures', async () => {
  let flushedCount = 0;
  const mockFetch = async (_url, init) => {
    const body = JSON.parse(String(init.body));
    flushedCount += body.events.length;
    return new Response(JSON.stringify({ status: 'queued' }), { status: 202 });
  };

  const client = new Traction({
    apiKey: 'sk_shutdown',
    host: 'https://traction.example.com',
    flushAt: 50,
    flushIntervalMs: 60000,
    fetch: mockFetch,
  });

  client.capture({ distinctId: 'u1', event: 'a' });
  client.capture({ distinctId: 'u2', event: 'b' });
  await client.shutdown();
  assert.equal(flushedCount, 2);

  client.capture({ distinctId: 'u3', event: 'after_shutdown' });
  assert.equal(client.pendingCount, 0);
});
