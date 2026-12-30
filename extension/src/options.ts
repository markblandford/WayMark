import type { Result } from './api.ts';
import type { State } from './sync.ts';
import { chromeBrowser } from './browser.ts';
import { beginSave, connectionMessage } from './options-logic.ts';
import type { Settings } from './settings.ts';
import { $, renderStatus } from './ui.ts';
import { ALL_SITES, AUTO_SETTING, turnOff, turnOn } from './autocapture.ts';
import { originPattern } from './settings.ts';

const b = chromeBrowser();
const server = $('server') as HTMLInputElement;
const key = $('key') as HTMLInputElement;

function say(text: string, ok: boolean): void {
  const m = $('message');
  m.textContent = text;
  m.className = `message ${ok ? 'ok' : 'bad'}`;
}

async function load(): Promise<void> {
  const s = await b.storage.get<Settings>('settings');
  if (s) {
    server.value = s.origin;
    key.placeholder = `saved (${s.key.slice(0, 8)}…); leave empty to keep it`;
  }
  renderStatus(await b.storage.get<State>('state'));
}

$('settings').addEventListener('submit', (e) => {
  e.preventDefault();
  // No await before beginSave: it asks for access while the click is still
  // "user activation", or the browser would refuse to show the prompt.
  const savedKey = key.dataset.saved;
  beginSave(server.value, key.value, savedKey, b.requestOrigin, (s) =>
    b.sendMessage({ type: 'save-settings', origin: s.origin, key: s.key }).then(() => {}),
  ).then((r) => {
    if (r.ok) {
      key.value = '';
      say(r.message, true);
      void load();
    } else {
      say(r.error, false);
    }
  });
});

$('test').addEventListener('click', async () => {
  say('Testing…', true);
  const s = await b.storage.get<Settings>('settings');
  const r = await b.sendMessage<Result<{ id: number; email: string }>>({ type: 'test-connection' });
  const m = connectionMessage(r, s?.origin);
  say(m.text, m.ok);
});

$('sync-now').addEventListener('click', () => void b.sendMessage({ type: 'sync-now' }));
$('choose-waymark').addEventListener('click', () => void b.sendMessage({ type: 'choose-waymark' }));
$('choose-mine').addEventListener('click', () => void b.sendMessage({ type: 'choose-mine' }));

b.storage.onChanged(async (k) => {
  if (k === 'state') renderStatus(await b.storage.get<State>('state'));
});

// The saved key is kept in a data attribute so an empty field means "keep it".
void b.storage.get<Settings>('settings').then((s) => {
  if (s) key.dataset.saved = s.key;
});
void load();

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
