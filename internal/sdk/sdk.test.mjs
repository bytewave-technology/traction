// The browser script against a small stand-in for the browser: what leaves it,
// and what stays in it, with and without consent. Run by `make test`.
import assert from 'node:assert/strict';
import { readFileSync } from 'node:fs';
import { test } from 'node:test';
import vm from 'node:vm';

const code = readFileSync(new URL('./sdk.js', import.meta.url), 'utf8');

function storage() {
  const kept = new Map();
  return {
    kept,
    getItem: (k) => kept.get(k) ?? null,
    setItem: (k, v) => kept.set(k, String(v)),
    removeItem: (k) => kept.delete(k),
  };
}

function browser({ href = 'https://app.test/', project = {} } = {}) {
  const sent = [];
  const listeners = {};
  const location = new URL(href);
  const win = {
    location,
    localStorage: storage(),
    sessionStorage: storage(),
    history: {
      pushState: (_s, _t, url) => (location.href = new URL(url, location).href),
      replaceState: () => {},
    },
    crypto: globalThis.crypto,
    addEventListener: (name, fn) => ((listeners[name] ??= []).push(fn)),
    innerWidth: 1200,
    innerHeight: 800,
    rrweb: {
      record: (options) => {
        win.recording = options;
        return () => (win.recording = null);
      },
    },
  };
  const document = {
    title: 'Secret project',
    referrer: 'https://mail.test/?token=abc',
    visibilityState: 'visible',
    addEventListener: () => {},
    getElementsByTagName: () => [],
  };
  const fetch = async (url, init) => {
    const path = new URL(url).pathname;
    if (init?.body) sent.push({ path, body: JSON.parse(init.body) });
    const answer = path === '/ingest/flags'
      ? { flags: { beta: true }, flag_details: {}, replay_enabled: true, sdk_config: { autocapture: true }, ...project }
      : {};
    return { ok: true, json: async () => answer };
  };
  vm.runInNewContext(code, {
    window: win, document, fetch, URL, Blob, Response, navigator: {},
    setTimeout, clearTimeout, setInterval: () => 1, clearInterval: () => {},
  });
  const settle = () => new Promise((r) => setTimeout(r, 5));
  return {
    win,
    traction: win.traction,
    settle,
    kept: () => [...win.localStorage.kept.keys(), ...win.sessionStorage.kept.keys()],
    async events() {
      win.traction.flush();
      await settle();
      return sent.filter((s) => s.path === '/ingest/batch').flatMap((s) => s.body.events);
    },
    replays: () => sent.filter((s) => s.path === '/ingest/replay').flatMap((s) => s.body.events),
    hidePage: () => listeners.pagehide.forEach((fn) => fn()),
  };
}

test('without consent only page views leave, and nothing is kept', async () => {
  const b = browser();
  b.traction.init('pk', { host: 'https://t.test', consent: false });
  b.traction.identify('usr_1');
  b.traction.group('workspace', 'ws_1');
  b.traction.register({ plan: 'pro' });
  b.traction.capture('order_paid');
  b.traction.captureException(new Error('boom'));
  await b.settle();
  const events = await b.events();
  assert.deepEqual(events.map((e) => [e.event, e.distinct_id, e.session_id]), [['$pageview', '', '']]);
  assert.equal(events[0].properties.plan, undefined);
  assert.deepEqual(b.kept(), []);
  assert.equal(b.win.recording, undefined);
  assert.equal(b.traction.isFeatureEnabled('beta'), true, 'flags still work');
});

test('consent starts the rest; taking it back stops and forgets', async () => {
  const b = browser();
  b.traction.init('pk', { host: 'https://t.test', consent: false });
  await b.settle();
  b.traction.setConsent(true);
  await b.settle();
  assert.ok(b.win.recording);
  b.traction.identify('usr_1');
  b.traction.capture('order_paid');
  let events = await b.events();
  assert.deepEqual(events.slice(1).map((e) => [e.event, e.distinct_id]), [['$identify', 'usr_1'], ['order_paid', 'usr_1']]);
  assert.match(events[2].session_id, /^ses_/);

  b.traction.capture('last_agreed');
  b.traction.setConsent(false);
  assert.equal(b.win.recording, null);
  b.traction.capture('ignored');
  events = await b.events();
  assert.equal(events.at(-1).event, 'last_agreed');
  assert.deepEqual(b.kept(), []);

  b.traction.setConsent(true);
  await b.settle();
  assert.ok(b.win.recording, 'agreeing again records again');
});

test('a page that asks nobody works as before', async () => {
  const b = browser();
  b.traction.init('pk', { host: 'https://t.test' });
  await b.settle();
  b.win.history.pushState(null, '', '/pricing');
  await b.settle();
  const events = await b.events();
  assert.deepEqual(events.map((e) => [e.event, e.pathname]), [['$pageview', '/'], ['$pageview', '/pricing']]);
  assert.equal(events[0].properties.$title, 'Secret project');
  assert.ok(b.win.recording);
});

test('an explicit false wins over the project', async () => {
  const b = browser();
  b.traction.init('pk', { host: 'https://t.test', capturePageviews: false, replay: false });
  await b.settle();
  assert.equal(b.win.recording, undefined);
  assert.deepEqual(await b.events(), []);
  b.traction.capture('$pageview');
  assert.equal((await b.events()).length, 1);
});

test('masked parameters never leave', async () => {
  const b = browser({ href: 'https://app.test/reset?token=s3cret&tab=1#redirect=/w/acme' });
  b.traction.init('pk', { host: 'https://t.test', maskParams: ['token', 'redirect'] });
  await b.settle();
  const [e] = await b.events();
  assert.equal(e.url, 'https://app.test/reset?token=masked&tab=1#redirect=masked');
  assert.equal(e.referrer, 'https://mail.test/?token=masked');
});

test('maskAllText leaves the layout and none of the text', async () => {
  const b = browser();
  b.traction.init('pk', { host: 'https://t.test', maskAllText: true });
  await b.settle();
  assert.equal(b.win.recording.maskTextSelector, '*');
  const { emit } = b.win.recording;
  const shown = { class: 'row', 'data-state': 'open', 'aria-expanded': 'true', href: '#icon', src: 'https://app.test/logo.svg' };
  const hidden = { title: 'S3CRET', 'aria-label': 'S3CRET', placeholder: 'S3CRET', 'data-value': 'S3CRET', value: 'S3CRET' };
  const el = (tagName, attributes, childNodes = []) => ({ type: 2, tagName, attributes, childNodes });
  emit({ type: 4, data: { href: 'https://app.test/' } });
  emit({ type: 2, data: { node: el('body', { ...hidden, ...shown }, [
    el('a', { href: 'https://S3CRET.test' }), el('img', { src: 'https://S3CRET.test/a.png' }),
    el('link', { href: 'https://cdn.test/a.css' }), { type: 5, textContent: 'S3CRET' },
  ]) } });
  emit({ type: 3, data: { source: 0, adds: [{ node: el('i', { ...hidden }) }], attributes: [{ id: 1, attributes: { ...hidden, class: 'on' } }] } });
  emit({ type: 5, data: { tag: 'traction:console', payload: { message: 'S3CRET' } } });
  b.hidePage();
  await new Promise((r) => setTimeout(r, 50));
  const text = JSON.stringify(b.replays());
  assert.ok(!text.includes('S3CRET'), text);
  for (const [k, v] of Object.entries(shown)) assert.ok(text.includes(JSON.stringify({ [k]: v }).slice(1, -1)), k);
  assert.ok(text.includes('https://cdn.test/a.css'));
  assert.equal((await b.events())[0].properties.$title, undefined);
});
