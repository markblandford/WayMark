// Wires the background script: when backups run, one at a time, and what
// each message from the popup and options page does. Takes a Browser, so it
// is tested with a fake one.
import { makeClient, type Result } from './api.ts';
import { INITIAL, runBackup, type State } from './backup.ts';
import type { Browser, Message } from './browser.ts';
import type { Settings } from './settings.ts';
import { describe } from './status.ts';

export const DEBOUNCE_ALARM = 'backup-soon';
export const DEBOUNCE_MINUTES = 0.5; // about 30 seconds after the last change

/**
 * Runs fn one call at a time. A trigger that arrives during a run asks for
 * exactly one more run afterwards, however many triggers arrive; a forced
 * trigger makes that next run forced.
 */
export function singleFlight(fn: (force: boolean) => Promise<void>): (force?: boolean) => Promise<void> {
  let running: Promise<void> | undefined;
  let again = false;
  let againForced = false;
  return (force = false) => {
    if (running) {
      again = true;
      againForced ||= force;
      return running;
    }
    running = (async () => {
      let f = force;
      for (;;) {
        await fn(f);
        if (!again) break;
        f = againForced;
        again = againForced = false;
      }
    })().finally(() => {
      running = undefined;
    });
    return running;
  };
}

/** The state after new settings are saved: errors and pauses are cleared,
 *  and a different server starts from scratch. */
export function afterSettingsSaved(prev: Settings | undefined, next: Settings, state: State): State {
  if (!prev || prev.origin !== next.origin) return { status: 'ok' };
  return { ...state, status: 'ok', reason: undefined, message: undefined, running: undefined };
}

export function wire(b: Browser): { backup: (force?: boolean) => Promise<void> } {
  let importing = false;

  const settings = () => b.storage.get<Settings>('settings');
  const state = async () => (await b.storage.get<State>('state')) ?? INITIAL;
  const client = (s: Settings | undefined) => (s ? makeClient({ origin: s.origin, key: s.key, fetch: b.fetch }) : undefined);

  async function save(next: State) {
    await b.storage.set('state', next);
    await b.setBadge(describe(next).badge);
  }

  const backup = singleFlight(async (force) => {
    const s = await settings();
    const before = await state();
    if (s && (force || (before.status !== 'paused' && before.status !== 'key-rejected'))) {
      await save({ ...before, running: true });
    }
    const next = await runBackup({ client: client(s), readTree: () => b.bookmarkTree(), now: () => new Date() }, before, { force });
    await save({ ...next, running: undefined });
  });

  // Bookmark changes only schedule work: the handler returns immediately.
  b.onBookmarksChanged(() => {
    if (!importing) b.alarms.create(DEBOUNCE_ALARM, DEBOUNCE_MINUTES);
  });
  b.onImport(
    () => { importing = true; },
    () => { importing = false; b.alarms.create(DEBOUNCE_ALARM, DEBOUNCE_MINUTES); },
  );
  b.alarms.onAlarm((name) => {
    if (name === DEBOUNCE_ALARM) void backup();
  });

  // At browser start only the badge is restored (a paused or failing backup
  // stays visible). No backup runs at startup.
  b.onStartup(() => {
    void state().then((st) => b.setBadge(describe(st).badge));
  });

  b.onMessage(async (msg: Message) => {
    switch (msg.type) {
      case 'backup-now':
        await backup(false);
        return state();
      case 'backup-anyway':
        await backup(true);
        return state();
      case 'save-settings': {
        const next: Settings = { origin: msg.origin, key: msg.key };
        const prev = await settings();
        await b.storage.set('settings', next);
        await save(afterSettingsSaved(prev, next, await state()));
        return { ok: true };
      }
      case 'test-connection': {
        const c = client(await settings());
        if (!c) return { kind: 'unreachable', message: 'Save the settings first.' } satisfies Result<never>;
        return c.me();
      }
    }
  });

  return { backup };
}
