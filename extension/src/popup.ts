import type { State } from './backup.ts';
import { chromeBrowser } from './browser.ts';
import { $, renderStatus } from './ui.ts';

const b = chromeBrowser();

async function refresh(): Promise<void> {
  renderStatus(await b.storage.get<State>('state'));
}

$('backup-now').addEventListener('click', () => void b.sendMessage({ type: 'backup-now' }));
$('backup-anyway').addEventListener('click', () => void b.sendMessage({ type: 'backup-anyway' }));
$('open-options').addEventListener('click', (e) => {
  e.preventDefault();
  void chrome.runtime.openOptionsPage();
});
b.storage.onChanged((k) => {
  if (k === 'state') void refresh();
});
void refresh();
