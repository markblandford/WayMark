// The popup (docs/extension.md): this page first (capture), then its note and
// tags read-only with links to edit them in WayMark, then a one-line sync
// status. Decisions live in popup-view.ts, capture-actions.ts and notes.ts;
// this file only renders and wires events.
import { makeClient } from './api.ts';
import { chromeBrowser, type TabInfo } from './browser.ts';
import { CHECKING, isWebPage, popupCapture, type CaptureReply } from './capture-actions.ts';
import { loadNotes } from './notes.ts';
import { editLinks, notePreview, syncLine } from './popup-view.ts';
import type { Settings } from './settings.ts';
import type { State } from './sync.ts';
import { $, renderStatus } from './ui.ts';

const b = chromeBrowser();
const timeOnly = (iso: string) => new Date(iso).toLocaleTimeString([], { hour: '2-digit', minute: '2-digit' });

// The tab the popup is about. In the e2e test build only (which is granted
// all sites in place of a toolbar click), "?tab=<id>" names it, since a test
// can't open the real popup over a page.
async function popupTab(): Promise<TabInfo | undefined> {
  const override = new URLSearchParams(location.search).get('tab');
  if (override && (chrome.runtime.getManifest().host_permissions ?? []).includes('<all_urls>')) return b.getTab(Number(override));
  return b.activeTab();
}

// ---- Sync: one line, opening by itself when the user must act ----

let syncOpened = false;
async function renderSync(): Promise<void> {
  const st = await b.storage.get<State>('state');
  const s = syncLine(st, timeOnly);
  $('sync-line').textContent = s.line;
  renderStatus(st);
  if (s.expanded && !syncOpened) {
    ($('sync') as HTMLDetailsElement).open = true;
    syncOpened = true;
  }
}
$('sync-now').addEventListener('click', () => void b.sendMessage({ type: 'sync-now' }));
$('choose-waymark').addEventListener('click', () => void b.sendMessage({ type: 'choose-waymark' }));
$('choose-mine').addEventListener('click', () => void b.sendMessage({ type: 'choose-mine' }));
$('open-options').addEventListener('click', () => b.openOptions());
b.storage.onChanged((k) => {
  if (k === 'state') void renderSync();
});

// ---- This page: title, address, Save page / Update page ----

const captureBtn = $('capture-btn') as HTMLButtonElement;
let capturing: { tabId: number; save: boolean } | undefined;

function showOpenLink(href: string): void {
  const a = $('open-link') as HTMLAnchorElement;
  a.href = href;
  a.hidden = false;
}

async function renderPage(): Promise<void> {
  const tab = await popupTab();
  $('page-title').textContent = tab?.title || 'This page';
  $('page-url').textContent = tab?.url && isWebPage(tab.url) ? tab.url.replace(/^https?:\/\//, '') : '';
  const view = popupCapture(tab, tab?.url ? await b.isBookmarked(tab.url) : false);
  capturing = undefined;
  captureBtn.disabled = true;
  switch (view.state) {
    case 'waiting':
      captureBtn.textContent = CHECKING; // shown again when the page finishes loading
      return;
    case 'unavailable':
      captureBtn.hidden = true;
      $('capture-result').textContent = view.note;
      return;
    case 'ready':
      captureBtn.hidden = false;
      captureBtn.textContent = view.label;
      captureBtn.disabled = false;
      capturing = { tabId: tab!.id, save: view.save };
  }
}

captureBtn.addEventListener('click', async () => {
  if (!capturing) return;
  const { tabId, save } = capturing;
  captureBtn.disabled = true;
  $('capture-result').textContent = save ? 'Saving…' : 'Capturing…';
  const r = await b.sendMessage<CaptureReply>({ type: 'capture', tabId, save });
  if (r.kind === 'ok') {
    $('capture-result').textContent = r.saved ? 'Saved to the WayMark Inbox and captured.' : 'Captured.';
    showOpenLink(r.link);
    if (r.saved) {
      captureBtn.textContent = 'Update page';
      capturing = { tabId, save: false };
    }
    captureBtn.disabled = false;
    void renderNotes(); // the page (and its capture) exists now
  } else {
    $('capture-result').textContent = r.message;
    captureBtn.disabled = false;
  }
});

// ---- Note and tags, read-only, with links to edit them in WayMark ----

let fullNote = '';
let thumbUrl: string | undefined;

function noteStatus(text: string): void {
  const p = $('note-status');
  p.textContent = text;
  p.hidden = !text;
}

async function renderNotes(): Promise<void> {
  const tab = await popupTab();
  const s = await b.storage.get<Settings>('settings');
  if (!tab || !isWebPage(tab.url) || !s) return;
  noteStatus('Loading…');
  const client = makeClient({ origin: s.origin, key: s.key, fetch: b.fetch });
  const v = await loadNotes({
    isBookmarked: (u) => b.isBookmarked(u),
    client,
    syncNow: () => b.sendMessage({ type: 'sync-now' }).then(() => {}),
    progress: noteStatus,
  }, tab.url);
  if (v.state === 'not-bookmarked') return noteStatus(''); // only "Save page" is offered
  if (v.state === 'unavailable') return noteStatus(v.message);
  noteStatus('');
  const p = v.page;
  if (p.title) $('page-title').textContent = p.title;
  showOpenLink(`${s.origin}/pages/${p.id}`);

  const links = editLinks(s.origin, p.id, p.notes !== '');
  const editNote = $('edit-note') as HTMLAnchorElement;
  $('edit-note-label').textContent = links.note.label; // the icon stays
  editNote.href = links.note.href;
  ($('edit-tags') as HTMLAnchorElement).href = links.tags.href;
  fullNote = p.notes;
  const preview = notePreview(p.notes);
  $('note-text').textContent = preview.text;
  $('note-text').hidden = !p.notes;
  $('show-all').hidden = !preview.truncated;
  $('show-all').textContent = 'Show all';
  $('tags-line').textContent = p.tags.length ? `Tags: ${p.tags.join(', ')}` : 'No tags';
  $('note-section').hidden = false;

  if (p.capture) {
    const r = await client.pageThumb(p.id);
    if (r.kind === 'ok') {
      if (thumbUrl) URL.revokeObjectURL(thumbUrl);
      thumbUrl = URL.createObjectURL(r.value);
      const img = $('thumb') as HTMLImageElement;
      img.src = thumbUrl;
      img.hidden = false;
    }
  }
}

$('show-all').addEventListener('click', () => {
  const expanded = $('note-text').classList.toggle('expanded');
  $('note-text').textContent = expanded ? fullNote : notePreview(fullNote).text;
  $('show-all').textContent = expanded ? 'Show less' : 'Show all';
});

// A page still loading when the popup opened is checked again once it's done.
b.onTabLoaded((t) => {
  if (t.active && !capturing) {
    void renderPage();
    void renderNotes();
  }
});
addEventListener('pagehide', () => {
  if (thumbUrl) URL.revokeObjectURL(thumbUrl);
});

void renderSync();
void renderPage();
void renderNotes();
