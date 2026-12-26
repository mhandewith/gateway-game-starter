import test from 'node:test';
import assert from 'node:assert/strict';
import { createVersionMonitor, updateURL, installVersionNotice } from '../web/version-monitor.js';

const oldBuild = 'a'.repeat(64);
const newBuild = 'b'.repeat(64);
const response = (build) => ({ ok: true, json: async () => ({ build, version: 'commit' }) });

test('detects a new deployment, including the first check; does not repeatedly notify', async () => {
  const updates = [];
  let latest = newBuild;
  const monitor = createVersionMonitor({
    loadedBuild: oldBuild, endpoint: '/version', onUpdate: (update) => updates.push(update),
    fetchImpl: async (url, options) => {
      assert.equal(url, '/version');
      assert.equal(options.cache, 'no-store');
      return response(latest);
    },
  });
  await monitor.check();
  await monitor.check();
  assert.equal(updates.length, 1);
  assert.equal(monitor.latest.build, newBuild);
  latest = oldBuild;
  await monitor.check();
  assert.equal(monitor.latest, null);
  assert.equal(updates[1], null);
});

test('missing, malformed and unreachable endpoints do not request a reload', async () => {
  let called = 0;
  const options = { loadedBuild: oldBuild, endpoint: '/version', onUpdate: () => called++ };
  for (const fetchImpl of [
    async () => { throw new Error('offline'); },
    async () => ({ ok: false }),
    async () => response('malformed'),
    async () => ({ ok: true, json: async () => { throw new Error('not JSON'); } }),
    async () => response(oldBuild),
  ]) {
    assert.equal(await createVersionMonitor({ ...options, fetchImpl }).check(), null);
  }
  assert.equal(called, 0);
});

test('overlapping version checks make only one request', async () => {
  let finish;
  let calls = 0;
  const monitor = createVersionMonitor({
    loadedBuild: oldBuild, endpoint: '/version', onUpdate: () => {},
    fetchImpl: () => { calls++; return new Promise((resolve) => { finish = resolve; }); },
  });
  const first = monitor.check();
  await monitor.check();
  assert.equal(calls, 1);
  finish(response(newBuild));
  await first;
  assert.equal(monitor.latest.build, newBuild);
});

test('update navigation is app-specific and never replays a launch token', () => {
  const result = new URL(updateURL('https://games.example/apps/game/?role=player#token=secret', newBuild));
  assert.equal(result.pathname, '/apps/game/');
  assert.equal(result.searchParams.get('role'), 'player');
  assert.equal(result.searchParams.get('build'), newBuild);
  assert.equal(result.hash, '');
});

test('update button waits for the active gameplay action and does not clear shared storage', async () => {
  const original = {
    document: globalThis.document, window: globalThis.window, fetch: globalThis.fetch,
  };
  let allowed = false;
  let navigated = null;
  let click;
  const notice = { hidden: true };
  const message = { textContent: '' };
  const button = { disabled: false, addEventListener: (name, fn) => { if (name === 'click') click = fn; } };
  try {
    globalThis.document = {
      hidden: false,
      querySelector: () => ({ content: oldBuild }),
      getElementById: (id) => ({ 'game-update': notice, 'game-update-message': message, 'game-update-button': button })[id],
      addEventListener: () => {},
    };
    globalThis.window = {
      location: { href: 'https://games.example/apps/game/', replace: (url) => { navigated = url; } },
      addEventListener: () => {},
      setInterval: () => {},
    };
    globalThis.fetch = async () => response(newBuild);
    installVersionNotice({ apiBase: '/api/apps/game/v1', canUpdate: () => allowed });
    await new Promise((resolve) => setImmediate(resolve));
    assert.equal(notice.hidden, false);
    click();
    assert.equal(navigated, null);
    assert.match(message.textContent, /Finish the current action/);
    allowed = true;
    click();
    assert.equal(new URL(navigated).searchParams.get('build'), newBuild);
    assert.equal(button.disabled, true);
  } finally {
    Object.assign(globalThis, original);
  }
});
