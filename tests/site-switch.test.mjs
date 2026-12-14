import test from 'node:test';
import assert from 'node:assert/strict';
import { readFileSync } from 'node:fs';
import vm from 'node:vm';
import { pacFor } from '../extension/routes.js';

test('site rule respects label boundaries and never falls back to DIRECT for a match', () => {
  const context = { dnsDomainIs: (host, suffix) => host.endsWith(suffix) };
  vm.runInNewContext(pacFor('example.co.uk', 51008), context);
  for (const host of ['example.co.uk', 'www.example.co.uk', 'SHOP.Example.co.uk.']) {
    assert.equal(context.FindProxyForURL('', host), 'SOCKS5 127.0.0.1:51008');
  }
  for (const host of ['co.uk', 'otherexample.co.uk', 'example.co.uk.attacker.test', 'other.uk']) {
    assert.equal(context.FindProxyForURL('', host), 'DIRECT');
  }
  assert.throws(() => pacFor('bad";return "DIRECT', 51008));
  assert.throws(() => pacFor('foo.test', 0));
});

test('standalone manifest limits the extension to browser routing and storage', () => {
  const read = (path) => readFileSync(new URL('../extension/' + path, import.meta.url), 'utf8');
  const vpn = JSON.parse(read('manifest.json'));
  assert.equal(vpn.externally_connectable, undefined);
  assert.equal(vpn.incognito, 'not_allowed');
  assert.equal(vpn.commands['toggle-site-switch'].suggested_key.mac, 'Option+Shift+V');
  assert.ok(vpn.permissions.includes('proxy'));
  assert.ok(
    !vpn.permissions.some((p) => ['sidePanel', 'scripting', 'downloads', 'webRequest'].includes(p)),
  );
  assert.equal(vpn.content_scripts, undefined);
  assert.equal(vpn.host_permissions, undefined);
  assert.equal(vpn.action.default_popup, undefined);
  assert.match(read('routes.js'), /chrome\.action\.onClicked/);
  assert.doesNotMatch(read('routes.js'), /sidePanel|armTab|\.\.\//);
});

test('one shared proxy covers saved sites and only their label boundaries', () => {
  const context = {};
  vm.runInNewContext(pacFor(['a.github.io', 'example.co.uk'], 51009), context);
  for (const host of ['a.github.io', 'www.a.github.io', 'EXAMPLE.co.uk.', 'news.example.co.uk']) {
    assert.equal(context.FindProxyForURL('', host), 'SOCKS5 127.0.0.1:51009');
  }
  for (const host of [
    'github.io',
    'b.github.io',
    'example.co.uk.test',
    'myexample.co.uk',
    'localhost',
  ]) {
    assert.equal(context.FindProxyForURL('', host), 'DIRECT');
  }
  assert.throws(() => pacFor([], 51009));
  assert.throws(() => pacFor(['a.github.io', '".bad.test'], 51009));
});

function event() {
  const callbacks = new Set();
  return {
    addListener: (fn) => callbacks.add(fn),
    removeListener: (fn) => callbacks.delete(fn),
    fire: (...args) => {
      for (const fn of callbacks) fn(...args);
    },
  };
}

test('restores saved domains cold, handles reloads, and allows forgetting when the helper is down', async (t) => {
  const original = globalThis.chrome;
  t.after(() => {
    globalThis.chrome = original;
  });
  const api = await import('../extension/routes.js?storage');
  const stored = { siteSwitchSites: ['example.co.uk', 'second.test'] };
  const active = { id: 10, url: 'https://www.example.co.uk/path?view=demo' };
  const requests = [],
    marks = new Map(),
    ports = [];
  const settings = {
    levelOfControl: 'controllable_by_this_extension',
    value: { mode: 'system' },
    async get() {
      return this;
    },
    async set({ value }) {
      this.value = value;
      this.levelOfControl = 'controlled_by_this_extension';
    },
    async clear() {
      this.value = { mode: 'system' };
      this.levelOfControl = 'controllable_by_this_extension';
    },
    onChange: event(),
  };
  let offline = false;
  globalThis.chrome = {
    proxy: { settings },
    tabs: {
      onRemoved: event(),
      onUpdated: event(),
      onReplaced: event(),
      query: async () => [active],
      get: async () => active,
      reload: async () => {},
    },
    storage: {
      local: { get: async () => stored, set: async (data) => Object.assign(stored, data) },
      session: { remove: async () => {} },
    },
    contextMenus: { onClicked: event() },
    action: {
      onClicked: event(),
      setBadgeBackgroundColor: async () => {},
      setTitle: async () => {},
      setBadgeText: async ({ tabId, text }) => marks.set(tabId, text),
    },
    runtime: {
      id: 'test',
      getURL: (path) => 'chrome-extension://test/' + path,
      getManifest: () => ({ action: { default_title: 'Site Switch' } }),
      onInstalled: event(),
      onStartup: event(),
      sendNativeMessage: async () => ({ saved: true, site: 'third.test' }),
      connectNative() {
        const port = {
          onDisconnect: event(),
          onMessage: event(),
          disconnect() {},
          postMessage(req) {
            requests.push(req);
            if (offline) this.onDisconnect.fire();
            else this.onMessage.fire({ port: 51009 });
          },
        };
        ports.push(port);
        return port;
      },
    },
  };
  const settle = () => new Promise((resolve) => setImmediate(resolve));
  api.setupSiteSwitch();
  await settle();
  assert.deepEqual(requests, [
    { action: 'listen', sites: ['example.co.uk', 'second.test'], warm: false },
  ]);
  assert.equal(marks.get(10), 'NL');
  marks.clear();
  chrome.tabs.onUpdated.fire(10, { status: 'complete' }, active);
  await settle();
  assert.equal(marks.get(10), 'NL');
  chrome.tabs.onRemoved.fire(10);
  assert.deepEqual(stored.siteSwitchSites, ['example.co.uk', 'second.test']);
  active.url = 'https://news.third.test/path?view=demo';
  active.id = 11;
  chrome.action.onClicked.fire(active);
  await settle();
  assert.equal(ports.length, 1);
  assert.equal(requests.at(-1).warm, true);
  assert.deepEqual(stored.siteSwitchSites, ['example.co.uk', 'second.test', 'third.test']);
  await api.toggleSiteSwitch(active);
  assert.deepEqual(stored.siteSwitchSites, ['example.co.uk', 'second.test']);
  const sender = { id: 'test', url: chrome.runtime.getURL('profiles.html') };
  const remove = { action: 'remove', site: 'example.co.uk' };
  await assert.rejects(api.manageSiteSwitch(remove, { ...sender, url: active.url }));
  offline = true;
  ports[0].onDisconnect.fire();
  await settle();
  assert.match(settings.value.pacScript.data, /127\.0\.0\.1:1"/);
  await api.manageSiteSwitch(remove, sender);
  assert.deepEqual(stored.siteSwitchSites, ['second.test']);
  assert.doesNotMatch(settings.value.pacScript.data, /example\.co\.uk/);
  await api.manageSiteSwitch({ action: 'remove', site: 'second.test' }, sender);
  assert.deepEqual(stored.siteSwitchSites, []);
  assert.equal(settings.value.mode, 'system');
});
