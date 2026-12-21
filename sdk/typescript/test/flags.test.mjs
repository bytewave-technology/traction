import test from 'node:test';
import assert from 'node:assert/strict';
import { readFileSync } from 'node:fs';
import { createTraction } from '../dist/index.js';

const { bundle, cases } = JSON.parse(readFileSync(new URL('../../testdata/flag-cases.json', import.meta.url), 'utf8'));

test('decides flags exactly as the server does', async () => {
  const sent = [];
  const client = createTraction({
    apiKey: 'sk_test',
    host: 'https://traction.example.com',
    enableLocalEvaluation: true,
    flushIntervalMs: 60000,
    fetch: async (url, init) => {
      if (String(url).includes('definitions')) return new Response(JSON.stringify(bundle), { status: 200 });
      if (String(url).includes('stream')) return new Response('', { status: 503 });
      sent.push(...JSON.parse(String(init.body)).events);
      return new Response('{}', { status: 202 });
    },
  });
  await client.syncDefinitions();
  for (const c of cases) {
    const got = client.getFeatureFlagLocal(c.flag, c.distinct_id, c.properties, c.groups);
    assert.deepEqual(
      { variant: got.variant, value: got.value, enabled: got.enabled, reason: got.reason },
      c.want,
      `${c.flag} for ${c.distinct_id} ${JSON.stringify(c.properties)} ${JSON.stringify(c.groups)}`
    );
  }
  await client.shutdown();
  assert.equal(sent.at(-1).properties.$feature_flag_reason, cases.at(-1).want.reason);
});
