import test from 'node:test';
import assert from 'node:assert/strict';
import {
  createGatewayAppBar, APP_CHROME_URL, DEFAULT_GATEWAY_LINKS, displayInitial, isCanonicalUUID, isSameOriginPath,
  profilePictureImageUrl, validateAppChromeResponse, validateProfilePicturesResponse,
} from '../web/gateway-app-bar.js';

const UUID_A = '71dc7b8d-389f-45ea-b1f7-47f9548c5313';
const UUID_B = '11111111-2222-4333-8444-555555555555';
const UUID_C = 'aaaaaaaa-bbbb-4ccc-8ddd-eeeeeeeeeeee';

function durableChrome(overrides = {}) {
  return {
    schemaVersion: 1,
    account: {
      username: 'ada',
      displayName: 'Ada',
      avatarId: 'star',
      avatarObjectId: UUID_A,
      avatarUrl: `/api/gateway/v1/objects/${UUID_A}/images/0`,
      preferencesVersion: 4,
    },
    links: { ...DEFAULT_GATEWAY_LINKS },
    ...overrides,
  };
}

test('validates durable and anonymous app-chrome responses with documented fields', () => {
  assert.equal(APP_CHROME_URL, '/api/gateway/v1/app-chrome');
  const durable = validateAppChromeResponse(durableChrome());
  assert.equal(durable.ok, true);
  assert.equal(durable.account.displayName, 'Ada');
  assert.equal(durable.account.avatarObjectId, UUID_A);
  assert.deepEqual(durable.links, DEFAULT_GATEWAY_LINKS);

  const guest = validateAppChromeResponse({
    schemaVersion: 1, account: null, links: { ...DEFAULT_GATEWAY_LINKS },
  });
  assert.equal(guest.ok, true);
  assert.equal(guest.account, null);

  const withoutAvatar = durableChrome();
  delete withoutAvatar.account.avatarObjectId;
  delete withoutAvatar.account.avatarUrl;
  const minimal = validateAppChromeResponse(withoutAvatar);
  assert.equal(minimal.ok, true);
  assert.equal(minimal.account.avatarObjectId, '');
  assert.equal(minimal.account.avatarUrl, '');
});

test('rejects invalid schema, account fields and links', () => {
  assert.equal(validateAppChromeResponse({ ...durableChrome(), schemaVersion: 2 }).ok, false);
  assert.equal(validateAppChromeResponse({ schemaVersion: 1, account: null }).ok, false);
  assert.equal(validateAppChromeResponse({
    ...durableChrome(),
    links: { ...DEFAULT_GATEWAY_LINKS, gatewayHome: 'https://example.com/' },
  }).ok, false);
  assert.equal(validateAppChromeResponse({
    ...durableChrome(),
    links: { ...DEFAULT_GATEWAY_LINKS, accountLogout: '//example.com/logout' },
  }).ok, false);
  assert.equal(validateAppChromeResponse({
    ...durableChrome(),
    links: { ...DEFAULT_GATEWAY_LINKS, profileAvatar: 'api/gateway/v1/profile/avatar' },
  }).ok, false);
  assert.equal(validateAppChromeResponse({
    ...durableChrome(),
    links: { ...DEFAULT_GATEWAY_LINKS, profilePictures: '/api/gateway/v1/objects\r\n' },
  }).ok, false);
  const badAvatar = durableChrome();
  badAvatar.account.avatarObjectId = 'not-a-uuid';
  assert.equal(validateAppChromeResponse(badAvatar).ok, false);
  const badUrl = durableChrome();
  badUrl.account.avatarUrl = 'https://example.com/avatar.png';
  assert.equal(validateAppChromeResponse(badUrl).ok, false);
  const extra = durableChrome();
  extra.account.role = 'admin';
  assert.equal(validateAppChromeResponse(extra).ok, false);
  const badVersion = durableChrome();
  badVersion.account.preferencesVersion = '4';
  assert.equal(validateAppChromeResponse(badVersion).ok, false);
});

test('validates avatar objects, sorts newest first and keeps newest per trimmed name', () => {
  const data = {
    objects: [
      { id: UUID_A, type: 'profile-picture', name: 'Knight', imageCount: 2, revision: 3, updatedAt: '2026-01-01T00:00:00Z' },
      { id: UUID_B, type: 'profile-picture', name: '  knight  ', imageCount: 1, revision: 7, updatedAt: '2026-03-01T00:00:00Z' },
      { id: UUID_C, type: 'profile-picture', name: 'Mage', imageCount: 3, revision: 1, updatedAt: '2026-02-01T00:00:00Z' },
      { id: 'bad-id', type: 'profile-picture', name: 'Bad ID', imageCount: 1, updatedAt: '2026-04-01T00:00:00Z' },
      { id: '22222222-3333-4444-8555-666666666666', type: 'other', name: 'Wrong type', imageCount: 1, updatedAt: '2026-04-01T00:00:00Z' },
      { id: '33333333-4444-4555-8666-777777777777', type: 'profile-picture', name: '   ', imageCount: 1, updatedAt: '2026-04-01T00:00:00Z' },
      { id: '44444444-5555-4666-8777-888888888888', type: 'profile-picture', name: 'No images', imageCount: 0, updatedAt: '2026-04-01T00:00:00Z' },
      { id: '55555555-6666-4777-8888-999999999999', type: 'profile-picture', name: 'Bad date', imageCount: 1, updatedAt: 'not a date' },
    ],
  };
  const result = validateProfilePicturesResponse(data);
  assert.deepEqual(result.map((item) => item.name), ['knight', 'Mage']);
  assert.equal(result[0].id, UUID_B);
  assert.equal(result[0].revision, 7);
  assert.equal(result[1].id, UUID_C);
  assert.deepEqual(validateProfilePicturesResponse({ objects: null }), null);
  assert.deepEqual(validateProfilePicturesResponse(null), null);
});

test('accepts lowercase, uppercase and mixed-case UUIDs and normalizes account avatar IDs', () => {
  const upper = UUID_A.toUpperCase();
  const mixed = '71Dc7B8d-389F-45ea-B1f7-47f9548C5313';
  assert.equal(isCanonicalUUID(UUID_A), true);
  assert.equal(isCanonicalUUID(upper), true);
  assert.equal(isCanonicalUUID(mixed), true);

  for (const value of [UUID_A, upper, mixed]) {
    const chrome = durableChrome();
    chrome.account.avatarObjectId = value;
    chrome.account.avatarUrl = `/api/gateway/v1/objects/${UUID_A}/images/0`;
    const result = validateAppChromeResponse(chrome);
    assert.equal(result.ok, true);
    assert.equal(result.account.avatarObjectId, UUID_A);
    assert.equal(result.account.avatarUrl, `/api/gateway/v1/objects/${UUID_A}/images/0`);
  }
});

test('rejects malformed UUIDs while keeping the hyphenated shape strict', () => {
  const malformed = [
    'not-a-uuid', '{71dc7b8d-389f-45ea-b1f7-47f9548c5313}',
    '71dc7b8d389f45eab1f747f9548c5313',
    '71dc7b8d-389f-45ea-b1f7-47f9548c531',
    '71dc7b8d-389f-45ea-b1f7-47f9548c53133',
    '71dc7b8d-389f-45ea-b1f7-47f9548c531g',
    '71dc7b8d-389f-45ea-b1f7_47f9548c5313',
    ' 71dc7b8d-389f-45ea-b1f7-47f9548c5313',
  ];
  for (const value of malformed) {
    assert.equal(isCanonicalUUID(value), false, `expected ${JSON.stringify(value)} to fail`);
    const chrome = durableChrome();
    chrome.account.avatarObjectId = value;
    assert.equal(validateAppChromeResponse(chrome).ok, false, `expected ${JSON.stringify(value)} to fail`);
  }
  assert.equal(isCanonicalUUID(''), false);
  assert.equal(isCanonicalUUID(null), false);
  assert.equal(isCanonicalUUID(42), false);
  const noAvatar = durableChrome();
  noAvatar.account.avatarObjectId = '';
  const noAvatarResult = validateAppChromeResponse(noAvatar);
  assert.equal(noAvatarResult.ok, true);
  assert.equal(noAvatarResult.account.avatarObjectId, '');
});

test('normalizes profile-picture UUIDs and image URLs to lowercase', () => {
  const upper = UUID_A.toUpperCase();
  const mixed = 'AaAaAaAa-BbBb-4cCc-8DdD-EeEeEeEeEeEe';
  const result = validateProfilePicturesResponse({
    objects: [
      { id: upper, type: 'profile-picture', name: 'Knight', imageCount: 2, revision: 3, updatedAt: '2026-01-01T00:00:00Z' },
      { id: mixed, type: 'profile-picture', name: 'Mage', imageCount: 3, revision: 1, updatedAt: '2026-02-01T00:00:00Z' },
      { id: '71DC7B8D-389F-45EA-B1F7-47F9548C531G', type: 'profile-picture', name: 'Bad', imageCount: 1, updatedAt: '2026-04-01T00:00:00Z' },
    ],
  });
  assert.deepEqual(result.map((item) => item.id), ['aaaaaaaa-bbbb-4ccc-8ddd-eeeeeeeeeeee', UUID_A]);
  assert.equal(profilePictureImageUrl(upper), `/api/gateway/v1/objects/${UUID_A}/images/0`);
  assert.equal(profilePictureImageUrl(mixed, 4), `/api/gateway/v1/objects/aaaaaaaa-bbbb-4ccc-8ddd-eeeeeeeeeeee/images/0?v=4`);
});

test('formats avatar image URLs and Unicode-safe initials', () => {
  assert.equal(isSameOriginPath('/'), true);
  assert.equal(isSameOriginPath('//'), false);
  assert.equal(profilePictureImageUrl(UUID_A), `/api/gateway/v1/objects/${UUID_A}/images/0`);
  assert.equal(profilePictureImageUrl(UUID_A, 4), `/api/gateway/v1/objects/${UUID_A}/images/0?v=4`);
  assert.equal(profilePictureImageUrl('bad'), '');
  assert.equal(displayInitial('Ada'), 'A');
  assert.equal(displayInitial('  '), '?');
  assert.equal(displayInitial('😀 Rider'), '😀');
  assert.equal(displayInitial('Éowyn'), 'É');
});

// Exercise the component itself with a minimal DOM and controlled Gateway responses.
class Element {
  constructor(tag) {
    this.tag = tag;
    this.children = [];
    this.dataset = {};
    this.attributes = {};
    this.handlers = {};
    this.classList = { toggle() {} };
  }
  append(...nodes) { this.children.push(...nodes); }
  replaceChildren(...nodes) { this.children = nodes; }
  setAttribute(name, value) { this.attributes[name] = value; }
  addEventListener(name, handler) { this.handlers[name] = handler; }
  focus() {}
  contains(node) { return this === node || this.children.some(child => child.contains(node)); }
  querySelector(selector) { return this.querySelectorAll(selector)[0] || null; }
  querySelectorAll(selector) {
    return this.children.flatMap(node => [
      ...(node.className?.split(' ').includes(selector.slice(1)) ? [node] : []),
      ...node.querySelectorAll(selector),
    ]);
  }
}
function fixture(fetchImpl, overrides = {}) {
  const body = new Element('body');
  const doc = { body, createElement: tag => new Element(tag), addEventListener() {} };
  return createGatewayAppBar({
    document: doc, container: body, sessionUrl: '/api/apps/example-game/v1/session',
    displayName: 'Ada', durable: true, isGuest: false, fetchImpl, ...overrides,
  });
}
const tick = () => new Promise(resolve => setImmediate(resolve));
const reply = data => ({ ok: true, json: async () => data });

test('opening before account bootstrap finishes loads available pictures and supports selection and clearing', async () => {
  let completeBootstrap;
  const calls = [];
  const appBar = fixture(async (url, options) => {
    calls.push({ url, options });
    if (url === APP_CHROME_URL) return new Promise(resolve => { completeBootstrap = resolve; });
    if (url === DEFAULT_GATEWAY_LINKS.profilePictures) return reply({ objects: [
      { id: UUID_B.toUpperCase(), type: 'profile-picture', name: 'Knight', imageCount: 1, revision: 5, updatedAt: '2026-12-26T00:00:00Z' },
    ] });
    return reply({});
  });
  const boot = appBar.bootstrapAccount();
  appBar.openPopover();
  assert.equal(calls.length, 1);
  completeBootstrap(reply(durableChrome()));
  await boot;
  await tick();
  const choice = appBar.popover.querySelector('.app-bar-picture-button');
  assert.ok(choice, 'the avatar choice renders after asynchronous bootstrap');
  assert.equal(choice.children[0].src, profilePictureImageUrl(UUID_B, 5));
  await choice.handlers.click();
  assert.deepEqual(JSON.parse(calls.at(-1).options.body), { objectId: UUID_B });
  assert.equal(calls.at(-1).options.method, 'PUT');
  assert.equal(appBar.getAccount().avatarObjectId, UUID_B);
  assert.equal(appBar.popover.querySelector('.app-bar-picture-button').attributes['aria-pressed'], 'true');
  await appBar.popover.querySelector('.app-bar-clear-avatar').handlers.click();
  assert.equal(calls.at(-1).options.method, 'DELETE');
  assert.equal(appBar.getAccount().avatarObjectId, '');
});

test('a failed or malformed picture list exposes a retry, not an empty list', async () => {
  let lists = 0;
  const appBar = fixture(async url => {
    if (url === APP_CHROME_URL) return reply(durableChrome());
    lists++;
    return reply(lists === 1 ? { objects: null } : { objects: [] });
  });
  await appBar.bootstrapAccount();
  appBar.openPopover();
  await tick();
  const retry = appBar.popover.querySelectorAll('.app-bar-action').find(button => button.textContent === 'Retry avatar choices');
  assert.ok(retry);
  retry.handlers.click();
  await tick();
  assert.equal(lists, 2);
  assert.equal(appBar.popover.querySelector('.app-bar-inline-error'), null);
});
test('guests, standalone and display screens never call account routes', async () => {
  for (const config of [
    { durable: false, isGuest: true },
    { mode: 'standalone' },
    { mode: 'display' },
  ]) {
    const appBar = fixture(() => assert.fail('Account route called for ineligible session'), config);
    await appBar.bootstrapAccount();
    appBar.openPopover();
    assert.equal(appBar.popover.querySelector('.app-bar-picture-button'), null);
    assert.equal(appBar.popover.querySelector('.app-bar-clear-avatar'), null);
  }
});
