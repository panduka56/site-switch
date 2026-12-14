// Changes come from Chrome gestures or the extension's own settings page.
const bridge = 'local.siteswitch.native';
const scope = 'regular_only';
const profiles = 'profiles.html';
const key = 'siteSwitchSites';
const badges = new Set();
let sites = [];
let connection;
let interrupted = false;
let tasks = Promise.resolve();

function serial(task) {
  const result = tasks.then(task);
  tasks = result.catch(() => {});
  return result;
}

function valid(site) {
  return (
    typeof site === 'string' &&
    site.length <= 253 &&
    /^(?:[a-z0-9][a-z0-9-]*\.)+[a-z0-9][a-z0-9-]*$/.test(site)
  );
}

export function pacFor(domains, port) {
  const list = Array.isArray(domains) ? domains : [domains];
  if (!list.length || !list.every(valid) || !Number.isInteger(port) || port < 1 || port > 65535) {
    throw Error('Invalid site or port.');
  }
  // A suffix lookup per label keeps the cost independent of the number of saved sites.
  return [
    'var sites = ' + JSON.stringify(Object.fromEntries(list.map((site) => [site, 1]))) + ';',
    'function FindProxyForURL(url, host) {',
    '  host = host.toLowerCase().replace(/\\.$/, "");',
    '  while (host.indexOf(".") !== -1) {',
    '    if (sites[host] === 1) return "SOCKS5 127.0.0.1:' + port + '";',
    '    host = host.slice(host.indexOf(".") + 1);',
    '  }',
    '  return "DIRECT";',
    '}',
  ].join('\n');
}

function hostname(tab) {
  if (!tab || tab.incognito || !/^https?:\/\//.test(tab.url || '')) return '';
  const url = new URL(tab.url);
  return url.port ? '' : url.hostname.replace(/\.$/, '');
}

function matching(host) {
  return sites.find((site) => host === site || host.endsWith('.' + site));
}

async function mark(id, text, title, color = '#006956') {
  try {
    await chrome.action.setBadgeBackgroundColor({ tabId: id, color });
    await chrome.action.setBadgeText({ tabId: id, text });
    await chrome.action.setTitle({ tabId: id, title });
  } catch {
    /* The tab can close while connecting. */
  }
}

async function updateBadge(tab) {
  const id = tab.id;
  const site = matching(hostname(tab));
  if (!site) {
    if (!badges.delete(id)) return;
    await mark(id, '', chrome.runtime.getManifest().action.default_title);
    return;
  }
  // Chrome resets per-tab action state on navigation, including same-site reloads.
  badges.add(id);
  return interrupted
    ? mark(id, '!', 'VPN unavailable for ' + site + '. Click to forget this site.', '#b93725')
    : mark(id, 'NL', site + ' · Netherlands enabled. Click to forget this site.');
}

async function refreshBadges() {
  if (!sites.length && !badges.size) return;
  await Promise.all((await chrome.tabs.query({})).map(updateBadge));
}

const current = () => chrome.proxy.settings.get({ incognito: false });
const owns = (setting) => setting.levelOfControl === 'controlled_by_this_extension';
function usable(setting) {
  return (
    owns(setting) ||
    (setting.levelOfControl === 'controllable_by_this_extension' &&
      ['direct', 'system'].includes(setting.value.mode))
  );
}

async function apply(list, port) {
  if (!usable(await current())) throw Error('An existing Chrome proxy or policy is active.');
  const pacScript = { data: pacFor(list, port), mandatory: true };
  await chrome.proxy.settings.set({ scope, value: { mode: 'pac_script', pacScript } });
  if (!owns(await current())) throw Error('Chrome proxy control changed.');
}

function disconnect() {
  const old = connection;
  connection = undefined;
  old?.disconnect();
}

// Only one listen request is outstanding at a time. The same native port
// serves every saved site, avoiding concurrent sessions with one provider key.
function listen(list, warm) {
  if (!connection) {
    const port = chrome.runtime.connectNative(bridge);
    connection = port;
    port.onDisconnect.addListener(() => {
      void chrome.runtime.lastError;
      void serial(async () => {
        if (connection !== port) return;
        connection = undefined;
        await restore();
      });
    });
  }
  const port = connection;
  return new Promise((resolve, reject) => {
    const timer = setTimeout(() => {
      disconnect();
      finish({ error: 'Connection timed out. Check your profile.' });
    }, 22000);
    const lost = () => finish({ error: 'Mac helper unavailable. Run the Site Switch installer.' });
    function finish(answer) {
      clearTimeout(timer);
      port.onMessage.removeListener(finish);
      port.onDisconnect.removeListener(lost);
      if (answer.error) reject(Error(answer.error));
      else resolve(answer.port);
    }
    port.onMessage.addListener(finish);
    port.onDisconnect.addListener(lost);
    try {
      port.postMessage({ action: 'listen', sites: list, warm });
    } catch {
      lost();
    }
  });
}

async function configure(list, tab) {
  if (!list.length) {
    await chrome.proxy.settings.clear({ scope });
    disconnect();
    return;
  }
  if (!usable(await current()))
    throw Error('Another proxy or policy is active. Your settings are unchanged.');
  if (JSON.stringify(list).length > 65000)
    throw Error('Remove a saved domain before adding another.');
  const port = await listen(list, Boolean(tab));
  if (tab) {
    if (hostname(await chrome.tabs.get(tab.id)) !== hostname(tab))
      throw Error('The page changed while connecting. Try again.');
  }
  await apply(list, port);
}

async function restore() {
  try {
    await configure(sites);
    interrupted = false;
  } catch {
    disconnect();
    interrupted = true;
    // Never reuse an expired native port. Retain the saved rules with no
    // direct fallback when we own the setting and the helper is unavailable.
    if (sites.length && owns(await current())) await apply(sites, 1);
  }
  await refreshBadges();
}

async function change(next, tab) {
  if (!tab) {
    // An unavailable helper or another proxy must never prevent forgetting a site.
    await chrome.storage.local.set({ [key]: next });
    sites = next;
    await restore();
    return;
  }
  try {
    await configure(next, tab);
    await chrome.storage.local.set({ [key]: next });
    sites = next;
    interrupted = false;
  } catch (e) {
    await restore();
    throw e;
  }
  await refreshBadges();
}

async function setupPage(problem = '') {
  await chrome.storage.session.set({ siteSwitchProblem: problem });
  await chrome.tabs.create({ url: chrome.runtime.getURL(profiles) });
}

async function toggle(tab) {
  if (!tab || tab.incognito) return;
  const host = hostname(tab);
  if (!host) throw Error('Click Site Switch on a public website in a regular Chrome tab.');
  const existing = matching(host);
  if (existing) {
    await change(sites.filter((site) => site !== existing));
  } else {
    const status = await chrome.runtime
      .sendNativeMessage(bridge, { action: 'status', host })
      .catch(() => {
        throw Error('Mac helper unavailable. Run the Site Switch installer.');
      });
    if (status.error) throw Error(status.error);
    if (!valid(status.site)) throw Error('Choose a public website with a domain name.');
    if (!status.saved) return setupPage();
    badges.add(tab.id);
    await mark(tab.id, '…', 'Connecting to the Netherlands');
    await change([...sites, status.site].sort(), tab);
  }
  const active = await chrome.tabs.get(tab.id).catch(() => null);
  if (hostname(active) === host) await chrome.tabs.reload(tab.id, { bypassCache: true });
}

export function toggleSiteSwitch(tab) {
  return serial(async () => {
    try {
      await toggle(tab || (await chrome.tabs.query({ active: true, lastFocusedWindow: true }))[0]);
    } catch (e) {
      await setupPage(e.message);
    }
  });
}

export function manageSiteSwitch(message, sender) {
  return serial(async () => {
    if (sender.id !== chrome.runtime.id || sender.url !== chrome.runtime.getURL(profiles)) {
      throw Error('Open VPN sites from the Site Switch menu.');
    }
    if (message.action === 'remove' && sites.includes(message.site)) {
      await change(sites.filter((site) => site !== message.site));
    } else if (message.action === 'profileChanged') {
      disconnect();
      if (message.removed) await change([]);
      else await restore();
    }
    return { ok: true };
  });
}

export function setupSiteSwitch() {
  chrome.runtime.onInstalled.addListener(() => {
    chrome.contextMenus.create({
      id: 'switch-profiles',
      title: 'Manage VPN sites',
      contexts: ['action'],
    });
  });
  chrome.action.onClicked.addListener((tab) => {
    void toggleSiteSwitch(tab);
  });
  chrome.contextMenus.onClicked.addListener((info) => {
    if (info.menuItemId === 'switch-profiles') void setupPage();
  });
  chrome.tabs.onRemoved.addListener((id) => {
    badges.delete(id);
  });
  chrome.tabs.onUpdated.addListener((id, change, tab) => {
    if ((sites.length || badges.has(id)) && (change.url || change.status === 'complete'))
      void updateBadge(tab);
  });
  chrome.tabs.onReplaced.addListener((added, removed) => {
    badges.delete(removed);
    if (sites.length)
      void chrome.tabs
        .get(added)
        .then(updateBadge)
        .catch(() => {});
  });
  chrome.proxy.settings.onChange.addListener(() => {
    void serial(async () => {
      if (!sites.length) return;
      const setting = await current();
      if (!owns(setting) && (!interrupted || usable(setting))) await restore();
    });
  });
  // Register for a cold Chrome start even when no tab is restored.
  chrome.runtime.onStartup.addListener(() => {});
  void serial(async () => {
    const stored = (await chrome.storage.local.get(key))[key];
    sites = Array.isArray(stored) ? [...new Set(stored.filter(valid))] : [];
    if (sites.length || owns(await current())) await restore();
  });
}
