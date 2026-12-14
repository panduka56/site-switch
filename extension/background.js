import { setupSiteSwitch, toggleSiteSwitch, manageSiteSwitch } from './routes.js';

void chrome.storage.local.setAccessLevel({ accessLevel: 'TRUSTED_CONTEXTS' });
setupSiteSwitch();

chrome.commands.onCommand.addListener((command, tab) => {
  if (command === 'toggle-site-switch') void toggleSiteSwitch(tab);
});

chrome.runtime.onMessage.addListener((message, sender, respond) => {
  if (message?.type !== 'SITE_SWITCH_SETTINGS') return;
  manageSiteSwitch(message, sender).then(respond, (error) =>
    respond({ ok: false, error: error.message }),
  );
  return true;
});
