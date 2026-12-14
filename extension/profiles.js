'use strict';
const $ = (id) => document.getElementById(id);
let saved = false;
const bridge = 'local.siteswitch.native';
async function ask(request) {
  const answer = await chrome.runtime.sendNativeMessage(bridge, request).catch(() => null);
  if (!answer)
    throw Error(
      'Mac helper unavailable. Run ./install.sh in the Site Switch folder and reload this tab.',
    );
  if (answer.error) throw Error(answer.error);
  return answer;
}
function show(message, problem = false) {
  $('status').textContent = message;
  $('status').className = problem ? 'problem' : '';
}
function busy(value) {
  for (const btn of document.querySelectorAll('button')) btn.disabled = value;
}
async function manage(request) {
  const result = await chrome.runtime.sendMessage({ type: 'SITE_SWITCH_SETTINGS', ...request });
  if (!result?.ok) throw Error(result?.error || 'Could not update the saved sites.');
}
function renderSites(sites = []) {
  $('count').textContent = String(sites.length);
  $('empty').hidden = sites.length > 0;
  $('sites').replaceChildren(
    ...sites.map((site) => {
      const item = document.createElement('li');
      const name = document.createElement('span');
      name.textContent = site;
      const button = document.createElement('button');
      button.className = 'quiet';
      button.textContent = 'Forget';
      button.setAttribute('aria-label', 'Forget ' + site);
      button.onclick = async () => {
        button.disabled = true;
        try {
          await manage({ action: 'remove', site });
          $('problem').hidden = true;
        } catch (error) {
          $('problem').textContent = error.message;
          $('problem').hidden = false;
          button.disabled = false;
        }
      };
      item.append(name, button);
      return item;
    }),
  );
}
chrome.storage.local.onChanged.addListener((changes) => {
  if (changes.siteSwitchSites) renderSites(changes.siteSwitchSites.newValue);
});
chrome.storage.local.get('siteSwitchSites').then((data) => renderSites(data.siteSwitchSites));
async function refresh() {
  saved = (await ask({ action: 'status' })).saved;
  $('saved').textContent = saved ? 'Saved in Keychain' : 'Needs a WireGuard .conf';
  $('intro').hidden = saved;
  $('forget').hidden = !saved;
  $('import').textContent = saved ? 'Replace' : 'Import .conf';
  $('import').disabled = false;
}
$('import').onclick = () => {
  $('file').value = '';
  $('file').click();
};
$('forget').onclick = async () => {
  if (
    !confirm(
      'Remove the Netherlands profile from Keychain and forget all VPN sites? Your downloaded file stays in place.',
    )
  )
    return;
  busy(true);
  try {
    await ask({ action: 'forget' });
    await manage({ action: 'profileChanged', removed: true });
    await refresh();
    show('Removed Netherlands.');
  } catch (e) {
    show(e.message, true);
  } finally {
    busy(false);
  }
};
chrome.commands.getAll().then((list) => {
  const key = list.find((item) => item.name === 'toggle-site-switch')?.shortcut;
  if (key) $('shortcut').textContent = key;
  else {
    $('keys').hidden = true;
    $('unassigned').hidden = false;
  }
});
chrome.storage.session.get('siteSwitchProblem').then(({ siteSwitchProblem }) => {
  if (siteSwitchProblem) {
    $('problem').textContent = siteSwitchProblem;
    $('problem').hidden = false;
    chrome.storage.session.remove('siteSwitchProblem');
  }
});
$('file').onchange = async () => {
  const file = $('file').files[0];
  if (!file) return;
  busy(true);
  try {
    if (!/\.conf$/i.test(file.name) || file.size > 32768)
      throw Error('Choose a WireGuard .conf smaller than 32 KB.');
    if (saved && !confirm('Replace the Netherlands profile in Keychain?')) return;
    await ask({ action: 'import', config: await file.text() });
    await manage({ action: 'profileChanged' });
    await refresh();
    $('problem').hidden = true;
    show('Profile saved. Click Site Switch on a website to enable the VPN.');
  } catch (e) {
    show(e.message, true);
  } finally {
    $('file').value = '';
    busy(false);
  }
};
refresh().catch((e) => show(e.message, true));
