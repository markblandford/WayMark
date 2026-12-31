// The options page's decisions, kept out of the DOM code so they can be tested.
import type { Result } from './api.ts';
import { originPattern, parseKey, parseServerUrl, type Settings } from './settings.ts';

export type SaveOutcome = { ok: true; message: string } | { ok: false; error: string };

/**
 * Validates the form and, if valid, asks the browser for access to the
 * server, then saves. Validation is synchronous and requestOrigin is called
 * before any await, because browsers only show the permission prompt during
 * the click that caused it.
 *
 * An empty key field keeps the saved key.
 */
export function beginSave(
  urlInput: string,
  keyInput: string,
  savedKey: string | undefined,
  requestOrigin: (pattern: string) => Promise<boolean>,
  save: (s: Settings) => Promise<void>,
): Promise<SaveOutcome> {
  const url = parseServerUrl(urlInput);
  if (!url.ok) return Promise.resolve({ ok: false, error: url.error });
  const key = keyInput.trim() === '' && savedKey ? { ok: true as const, value: savedKey } : parseKey(keyInput);
  if (!key.ok) return Promise.resolve({ ok: false, error: key.error });

  return requestOrigin(originPattern(url.value)).then(async (granted): Promise<SaveOutcome> => {
    if (!granted) {
      return { ok: false, error: 'WayMark needs access to your server to back up your bookmarks. Nothing was saved.' };
    }
    await save({ origin: url.value, key: key.value });
    return { ok: true, message: 'Saved.' };
  });
}

/** Where the options page remembers the last successful connection test. */
export const CONNECTED_KEY = 'connected';
export type Connected = { origin: string; email: string };

/**
 * Tests the connection for the saved settings (run right after saving, and by
 * "Test connection") and remembers a success for that server; a failure
 * forgets it, so the setup step shows as not done.
 */
export async function testAndRemember(
  d: { test(): Promise<Result<{ id: number; email: string }>>; storage: { set(k: string, v: unknown): Promise<void>; remove(k: string): Promise<void> } },
  origin: string | undefined,
): Promise<{ ok: boolean; text: string }> {
  const r = await d.test();
  if (r.kind === 'ok' && origin) await d.storage.set(CONNECTED_KEY, { origin, email: r.value.email } satisfies Connected);
  else await d.storage.remove(CONNECTED_KEY);
  return connectionMessage(r, origin);
}

export function connectionMessage(r: Result<{ id: number; email: string }>, origin: string | undefined): { ok: boolean; text: string } {
  switch (r.kind) {
    case 'ok':
      return { ok: true, text: `Connected as ${r.value.email}` };
    case 'unauthorized':
      if (r.inboxOnly) {
        return { ok: false, text: 'This key can only save to the Inbox (for a phone Shortcut). Create a Full key on the Devices page for this browser.' };
      }
      return { ok: false, text: 'The key was not accepted. Create a new one on the Devices page in WayMark and save it here.' };
    case 'unreachable':
      return { ok: false, text: origin ? `${r.message} (tried ${origin})` : r.message };
    default:
      return { ok: false, text: `The server refused the request: ${'message' in r ? r.message : r.kind}` };
  }
}
