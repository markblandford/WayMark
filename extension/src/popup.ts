import type { State } from './sync.ts';
import { chromeBrowser } from './browser.ts';
import { $, renderStatus } from './ui.ts';
import { CHECKING, isWebPage, popupCapture, type CaptureReply } from './capture-actions.ts';
import { makeClient } from './api.ts';
import { applySuggestion, discardDraft, keepDraft, loadNotes, pageFields, saveNotes, suggestTags, type Fields, type NotesDeps } from './notes.ts';
import type { Settings } from './settings.ts';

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

// The tab the popup is about. In the e2e test build only (which is granted
// all sites in place of a toolbar click), "?tab=<id>" names it, since a test
// can't open the real popup over a page.
async function popupTab() {
  const override = new URLSearchParams(location.search).get('tab');
  if (override && (chrome.runtime.getManifest().host_permissions ?? []).includes('<all_urls>')) return b.getTab(Number(override));
  return b.activeTab();
}

async function showCapture(): Promise<void> {
  const tab = await popupTab();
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
    if (r.saved) void showNotes(); // the page exists now: its note and tags can be edited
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

// Note and tags (docs/extension.md). Like the capture section, it's in the
// HTML from the start; only its state changes.
const notesEl = $('notes') as HTMLTextAreaElement;
const tagsEl = $('tags') as HTMLInputElement;
const saveBtn = $('notes-save') as HTMLButtonElement;
const discardBtn = $('notes-discard') as HTMLButtonElement;
let editing: { url: string; pageId: number; base: number; current: Fields; deps: NotesDeps } | undefined;
let allTags: string[] = [];

function notesState(state: 'loading' | 'off' | 'ready', message: string): void {
  $('notes-section').dataset.state = state;
  $('notes-status').textContent = message;
  const on = state === 'ready';
  notesEl.disabled = tagsEl.disabled = saveBtn.disabled = !on;
  if (!on) discardBtn.hidden = true;
}

function showDraftMark(draft: boolean): void {
  discardBtn.hidden = !draft;
  if (draft) $('notes-status').textContent = 'Unsaved draft.';
}

async function showNotes(): Promise<void> {
  editing = undefined;
  $('notes-current').hidden = true;
  const tab = await popupTab();
  const s = await b.storage.get<Settings>('settings');
  if (!tab || !isWebPage(tab.url)) return notesState('off', 'Pages like this have no note.');
  if (!s) return notesState('off', 'Set up WayMark in the options first.');
  notesState('loading', 'Loading…');
  const client = makeClient({ origin: s.origin, key: s.key, fetch: b.fetch });
  const deps: NotesDeps = {
    isBookmarked: (u) => b.isBookmarked(u),
    client,
    syncNow: () => b.sendMessage({ type: 'sync-now' }).then(() => {}),
    storage: b.storage,
    now: () => Date.now(),
    progress: (m) => { $('notes-status').textContent = m; },
  };
  const v = await loadNotes(deps, tab.url);
  if (v.state === 'not-bookmarked') return notesState('off', 'Save the page to add a note and tags.');
  if (v.state === 'unavailable') return notesState('off', v.message);
  editing = { url: tab.url, pageId: v.page.id, base: v.base, current: pageFields(v.page), deps };
  notesEl.value = v.fields.notes;
  tagsEl.value = v.fields.tags;
  notesState('ready', '');
  showDraftMark(v.draft);
  void client.tags().then((r) => { if (r.kind === 'ok') allTags = r.value; });
}

// Every change is kept as a draft (after a short pause), so closing the
// popup never loses text.
let draftTimer: ReturnType<typeof setTimeout> | undefined;
function onEdit(): void {
  clearTimeout(draftTimer);
  draftTimer = setTimeout(() => {
    if (!editing) return;
    const e = editing;
    void keepDraft(e.deps, e.url, e.pageId, e.base, { notes: notesEl.value, tags: tagsEl.value }, e.current).then(showDraftMark);
  }, 300);
}
notesEl.addEventListener('input', onEdit);
tagsEl.addEventListener('input', () => {
  onEdit();
  renderSuggestions();
});

function renderSuggestions(): void {
  const box = $('tag-suggestions');
  box.replaceChildren(...suggestTags(tagsEl.value, allTags).map((t) => {
    const btn = document.createElement('button');
    btn.type = 'button';
    btn.className = 'suggestion';
    btn.textContent = t;
    btn.addEventListener('click', () => {
      tagsEl.value = applySuggestion(tagsEl.value, t);
      tagsEl.focus();
      onEdit();
      renderSuggestions();
    });
    return btn;
  }));
}

saveBtn.addEventListener('click', async () => {
  if (!editing) return;
  const e = editing;
  clearTimeout(draftTimer);
  saveBtn.disabled = true;
  $('notes-status').textContent = 'Saving…';
  const fields = { notes: notesEl.value, tags: tagsEl.value };
  const out = await saveNotes(e.deps, e.url, e.pageId, e.base, fields);
  saveBtn.disabled = false;
  switch (out.kind) {
    case 'saved':
      e.base = out.edits;
      e.current = fields;
      $('notes-current').hidden = true;
      discardBtn.hidden = true;
      $('notes-status').textContent = 'Saved.';
      return;
    case 'changed':
      // Show what WayMark has now; keep the user's text to merge by hand.
      e.base = out.edits;
      e.current = out.current;
      $('notes-current-note').textContent = out.current.notes || '(no note)';
      $('notes-current-tags').textContent = out.current.tags ? `Tags: ${out.current.tags}` : 'No tags.';
      $('notes-current').hidden = false;
      discardBtn.hidden = false;
      $('notes-status').textContent = 'Changed elsewhere since you opened it. Merge your text with the current version, then save again.';
      return;
    case 'error':
      $('notes-status').textContent = `Not saved: ${out.message}`;
  }
});

discardBtn.addEventListener('click', async () => {
  if (!editing) return;
  const e = editing;
  clearTimeout(draftTimer);
  await discardDraft(e.deps, e.url);
  void showNotes(); // WayMark's current values
});

void showNotes();
