// The options page (docs/extension.md): setup as numbered steps that unlock
// in order (decided in setup.ts), folding into a summary once the first sync
// is done; then Capture and Sync.
import type { Result } from './api.ts';
import { makeClient } from './api.ts';
import type { State } from './sync.ts';
import { chromeBrowser } from './browser.ts';
import { mapTree } from './map.ts';
import { beginSave, testAndRemember, CONNECTED_KEY, type Connected } from './options-logic.ts';
import { browserName, devicesLink, firstSyncPreview, setupSteps, type Step } from './setup.ts';
import { parseServerUrl, type Settings } from './settings.ts';
import { $, renderStatus } from './ui.ts';
import { ALL_SITES, AUTO_SETTING, turnOff, turnOn } from './autocapture.ts';
import { originPattern } from './settings.ts';

const b = chromeBrowser();
const server = $('server') as HTMLInputElement;
const key = $('key') as HTMLInputElement;
const BROWSER_SYNC_KEY = 'browserSyncDone';
const STEPS: Step[] = ['server', 'key', 'save', 'browser-sync', 'first-sync'];

function say(id: string, text: string, ok: boolean): void {
  const m = $(id);
  m.textContent = text;
  m.className = `message ${ok ? 'ok' : 'bad'}`;
}

// ---- Steps ----

let wasComplete: boolean | undefined;
let previewFor: string | undefined; // the origin the first-sync preview was made for

async function render(): Promise<void> {
  const [settings, connected, browserSyncDone, state] = await Promise.all([
    b.storage.get<Settings>('settings'),
    b.storage.get<Connected>(CONNECTED_KEY),
    b.storage.get<boolean>(BROWSER_SYNC_KEY),
    b.storage.get<State>('state'),
  ]);
  const st = state ?? { status: 'unconfigured' as const };
  const steps = setupSteps({ serverInput: server.value, settings, connected, browserSyncDone: browserSyncDone === true, state: st });
  for (const step of STEPS) {
    const li = document.querySelector<HTMLElement>(`li[data-step="${step}"]`)!;
    li.dataset.state = steps[step];
    for (const el of li.querySelectorAll<HTMLInputElement | HTMLButtonElement>('input, button')) {
      if (el.id !== 'first-sync-start') el.disabled = steps[step] === 'locked';
    }
  }
  ($('browser-sync-done') as HTMLInputElement).checked = browserSyncDone === true;
  const url = parseServerUrl(server.value);
  ($('devices-link') as HTMLAnchorElement).href = url.ok ? devicesLink(url.value, browserName(navigator.userAgent)) : '#';

  // Done: a summary first, and the steps folded away (still reviewable).
  $('setup-done').hidden = !steps.complete;
  if (steps.complete && settings) {
    $('setup-done-text').textContent = connected ? `Connected to ${settings.origin} as ${connected.email}.` : `Connected to ${settings.origin}.`;
  }
  if (steps.complete !== wasComplete) {
    ($('setup') as HTMLDetailsElement).open = !steps.complete;
    wasComplete = steps.complete;
  }
  if (steps['first-sync'] === 'current' && settings && previewFor !== settings.origin) {
    previewFor = settings.origin;
    void preparePreview(settings);
  }
  renderStatus(st);
}

server.addEventListener('input', () => void render());
($('browser-sync-done') as HTMLInputElement).addEventListener('change', async (e) => {
  await b.storage.set(BROWSER_SYNC_KEY, (e.target as HTMLInputElement).checked);
  void render();
});

// ---- Save and connect: saving tests the connection by itself ----

const testConnection = async (origin: string | undefined) => {
  say('message', 'Testing the connection…', true);
  const m = await testAndRemember({
    test: () => b.sendMessage<Result<{ id: number; email: string }>>({ type: 'test-connection' }),
    storage: b.storage,
  }, origin);
  say('message', m.text, m.ok);
  void render();
};

$('settings').addEventListener('submit', (e) => {
  e.preventDefault();
  // No await before beginSave: it asks for access while the click is still
  // "user activation", or the browser would refuse to show the prompt.
  const savedKey = key.dataset.saved;
  beginSave(server.value, key.value, savedKey, b.requestOrigin, (s) =>
    b.sendMessage({ type: 'save-settings', origin: s.origin, key: s.key }).then(() => {}),
  ).then(async (r) => {
    if (!r.ok) return say('message', r.error, false);
    key.value = '';
    const s = await b.storage.get<Settings>('settings');
    if (s) {
      key.dataset.saved = s.key;
      key.placeholder = `saved (${s.key.slice(0, 8)}…); leave empty to keep it`;
    }
    previewFor = undefined; // a new server needs a new preview
    await testConnection(s?.origin);
  });
});

$('test').addEventListener('click', async () => {
  const s = await b.storage.get<Settings>('settings');
  await testConnection(s?.origin);
});

// ---- First sync: both sides first, then the user's choice ----

async function preparePreview(s: Settings): Promise<void> {
  const box = $('first-sync-preview');
  const start = $('first-sync-start') as HTMLButtonElement;
  box.replaceChildren();
  const line = (text: string) => {
    const p = document.createElement('p');
    p.textContent = text;
    box.append(p);
  };
  line('Comparing WayMark with this browser…');
  start.disabled = true;
  $('first-sync-choice').hidden = true;

  const client = makeClient({ origin: s.origin, key: s.key, fetch: b.fetch });
  const [pulled, native] = await Promise.all([client.pull(), b.bookmarkTree()]);
  const mapped = mapTree(native);
  const p = firstSyncPreview(
    pulled.kind === 'ok' && !pulled.value.notModified
      ? { kind: 'ok', version: pulled.value.version, roots: pulled.value.roots, current: pulled.value.current ?? null }
      : { kind: 'unreachable', message: pulled.kind === 'unreachable' ? pulled.message : 'WayMark didn’t answer as expected.' },
    { roots: mapped.roots, bookmarks: mapped.bookmarks },
  );
  box.replaceChildren();
  const n = (count: number) => `${count.toLocaleString()} bookmark${count === 1 ? '' : 's'}`;
  switch (p.kind) {
    case 'unreachable':
      line(`WayMark couldn’t be reached: ${p.message}`);
      start.textContent = 'Try again';
      start.disabled = false;
      start.dataset.retry = '1';
      return;
    case 'empty':
      line(`WayMark has no bookmarks yet. This browser’s ${n(p.browserCount)} will become its first version.`);
      break;
    case 'same':
      line(`WayMark already has this browser’s bookmarks (${n(p.count)}). Nothing needs to change.`);
      break;
    case 'choose': {
      line(`WayMark has ${n(p.server.count)}, last changed ${new Date(p.server.at).toLocaleString()} from ${p.server.from}.`);
      line(`This browser has ${n(p.browserCount)}.`);
      $('first-sync-choice').hidden = false;
      for (const el of document.querySelectorAll<HTMLElement>('.suggested')) el.hidden = el.dataset.for !== p.suggest;
      const radios = document.querySelectorAll<HTMLInputElement>('input[name="first-sync"]');
      for (const r of radios) r.checked = r.value === p.suggest;
      break;
    }
  }
  start.textContent = 'Start first sync';
  delete start.dataset.retry;
  start.disabled = p.kind === 'choose' && !p.suggest; // a choice is needed first
}

for (const r of document.querySelectorAll<HTMLInputElement>('input[name="first-sync"]')) {
  r.addEventListener('change', () => { ($('first-sync-start') as HTMLButtonElement).disabled = false; });
}

$('first-sync-start').addEventListener('click', async () => {
  const start = $('first-sync-start') as HTMLButtonElement;
  if (start.dataset.retry) {
    previewFor = undefined;
    return void render();
  }
  start.disabled = true;
  say('first-sync-message', 'Syncing…', true);
  const choice = document.querySelector<HTMLInputElement>('input[name="first-sync"]:checked')?.value;
  // Sync decides with live data; if it asks, answer with the choice made here.
  let st = await b.sendMessage<State>({ type: 'sync-now' });
  if (st?.status === 'choice' && choice) {
    st = await b.sendMessage<State>({ type: choice === 'waymark' ? 'choose-waymark' : 'choose-mine' });
  }
  if (st?.synced) say('first-sync-message', 'Done: this browser is in sync with WayMark.', true);
  else if (st?.status === 'choice') say('first-sync-message', 'Choose which bookmarks to keep above, then start again.', false);
  else say('first-sync-message', st?.message ?? 'The first sync didn’t finish. See Sync below.', false);
  start.disabled = false;
  void render();
});

// ---- Sync ----

$('sync-now').addEventListener('click', () => void b.sendMessage({ type: 'sync-now' }));
$('choose-waymark').addEventListener('click', () => void b.sendMessage({ type: 'choose-waymark' }));
$('choose-mine').addEventListener('click', () => void b.sendMessage({ type: 'choose-mine' }));

b.storage.onChanged((k) => {
  if (k === 'state') void render();
});

// The saved key is kept in a data attribute so an empty field means "keep it".
void b.storage.get<Settings>('settings').then((s) => {
  if (s) {
    server.value = s.origin;
    key.dataset.saved = s.key;
    key.placeholder = `saved (${s.key.slice(0, 8)}…); leave empty to keep it`;
  }
  void render();
});

// Automatic capture switch. The permission request must start inside the
// handler (no await before it), or the browser refuses to show the prompt.
const auto = $('auto-capture') as HTMLInputElement;
function captureSay(text: string | undefined, ok: boolean): void {
  const m = $('capture-message');
  m.textContent = text ?? '';
  m.className = `message ${ok ? 'ok' : 'bad'}`;
}
void Promise.all([b.storage.get<boolean>(AUTO_SETTING), b.hasOrigins(ALL_SITES)]).then(([on, has]) => {
  auto.checked = on === true && has;
});
auto.addEventListener('change', () => {
  if (auto.checked) {
    const request = b.requestOrigins(ALL_SITES);
    void turnOn(b, request).then((r) => {
      auto.checked = r.on;
      captureSay(r.message, r.on);
    });
  } else {
    void turnOff(b).then((r) => {
      captureSay(r.message, !r.serverAccessLost);
      $('regrant').hidden = !r.serverAccessLost;
    });
  }
});

// The server's pattern is known before any click, so the request below starts
// inside the click handler with no await, as browsers require.
let serverPattern: string | undefined;
void b.storage.get<Settings>('settings').then((s) => {
  if (s) serverPattern = originPattern(s.origin);
});
$('regrant').addEventListener('click', () => {
  if (!serverPattern) return;
  void b.requestOrigins([serverPattern]).then((ok) => {
    $('regrant').hidden = ok;
    captureSay(ok ? 'Access to your WayMark server is back.' : 'WayMark can’t sync without access to your server.', ok);
  });
});
