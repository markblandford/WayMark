import type { State } from './sync.ts';
import { chromeBrowser } from './browser.ts';
import { $, renderStatus } from './ui.ts';
import { CHECKING, popupCapture, type CaptureReply } from './capture-actions.ts';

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

// Save page / Update page for the current tab. Opening the popup gave the
// extension access to this tab (activeTab), so its address is readable. The
// section is in the HTML from the start, so the popup never changes size
// (Firefox may not resize a popup whose content grows after it opens).
const btn = $('capture-btn') as HTMLButtonElement;
let current: { tabId: number; save: boolean } | undefined;

async function showCapture(): Promise<void> {
  const tab = await b.activeTab();
  const view = popupCapture(tab, tab?.url ? await b.isBookmarked(tab.url) : false);
  current = undefined;
  btn.disabled = true;
  switch (view.state) {
    case 'waiting':
      btn.textContent = CHECKING; // shown again when the page finishes loading
      return;
    case 'unavailable':
      btn.textContent = 'Save page';
      $('capture-result').textContent = view.note;
      return;
    case 'ready':
      btn.textContent = view.label;
      btn.disabled = false;
      $('capture-result').textContent = '';
      current = { tabId: tab!.id, save: view.save };
  }
}

btn.addEventListener('click', async () => {
  if (!current) return;
  const { tabId, save } = current;
  btn.disabled = true;
  $('capture-result').textContent = save ? 'Saving…' : 'Capturing…';
  const r = await b.sendMessage<CaptureReply>({ type: 'capture', tabId, save });
  if (r.kind === 'ok') {
    $('capture-result').textContent = r.saved ? 'Saved to the WayMark Inbox and captured.' : 'Captured.';
    const link = $('capture-link') as HTMLAnchorElement;
    link.href = r.link;
    link.hidden = false;
  } else {
    $('capture-result').textContent = r.message;
    btn.disabled = false;
  }
});

// A page still loading when the popup opened is checked again once it's done.
b.onTabLoaded((t) => {
  if (t.active && !current) void showCapture();
});
void showCapture();
