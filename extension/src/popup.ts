import type { State } from './sync.ts';
import { chromeBrowser } from './browser.ts';
import { $, renderStatus } from './ui.ts';

const b = chromeBrowser();

async function refresh(): Promise<void> {
  renderStatus(await b.storage.get<State>('state'));
}

$('sync-now').addEventListener('click', () => void b.sendMessage({ type: 'sync-now' }));
$('choose-waymark').addEventListener('click', () => void b.sendMessage({ type: 'choose-waymark' }));
$('choose-mine').addEventListener('click', () => void b.sendMessage({ type: 'choose-mine' }));
$('open-options').addEventListener('click', (e) => {
  e.preventDefault();
  void chrome.runtime.openOptionsPage();
});
b.storage.onChanged((k) => {
  if (k === 'state') void refresh();
});
void refresh();
