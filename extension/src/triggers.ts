// Wires the background script: when syncs run, one at a time, and what each
// message from the popup and options page does. Takes a Browser, so it is
// tested with a fake one. Event handlers only schedule work and return.
import { makeClient, type Result } from './api.ts';
import { applyTree } from './apply.ts';
import { runCapture } from './capture-actions.ts';
import type { Browser, Message, Sender } from './browser.ts';
import type { Settings } from './settings.ts';
import { describe } from './status.ts';
import { INITIAL, migrate, runSync, type State, type StoredState, type Trigger } from './sync.ts';

export const DEBOUNCE_ALARM = 'backup-soon';
// Changes are sent about 3 seconds after the last one, by a plain timer
// (enough to collect a burst of edits into one version). The alarm is a
// backup in case the browser suspends the background script first:
// browsers allow alarms no sooner than 30 seconds.
export const QUICK_PUSH_MS = 3_000;
export const DEBOUNCE_MINUTES = 0.5;

/** Runs fn after ms; returns a function that cancels it. */
export type Schedule = (fn: () => void, ms: number) => () => void;
const timerSchedule: Schedule = (fn, ms) => {
  const t = setTimeout(fn, ms);
  return () => clearTimeout(t);
};
export const FOCUS_INTERVAL_MS = 5 * 60 * 1000; // at most one focus check every 5 minutes

/** Whether a window gaining focus should check for a newer version. */
export function shouldCheckOnFocus(now: number, lastCheckAt: number | undefined): boolean {
  return lastCheckAt === undefined || now - lastCheckAt >= FOCUS_INTERVAL_MS;
}

const PRIORITY: Record<Trigger, number> = { focus: 0, change: 1, 'sync-now': 2, 'choose-mine': 3, 'choose-waymark': 3 };

/**
 * Runs fn one call at a time. Triggers that arrive during a run collapse into
 * exactly one more run afterwards, with the most important of them.
 */
export function singleFlight(fn: (t: Trigger) => Promise<void>): (t: Trigger) => Promise<void> {
  let running: Promise<void> | undefined;
  let pending: Trigger | undefined;
  return (t) => {
    if (running) {
      if (!pending || PRIORITY[t] > PRIORITY[pending]) pending = t;
      return running;
    }
    running = (async () => {
      let current: Trigger | undefined = t;
      while (current) {
        await fn(current);
        current = pending;
        pending = undefined;
      }
    })().finally(() => {
      running = undefined;
    });
    return running;
  };
}

/** The state after new settings are saved: a different server starts from
 *  scratch; errors are cleared; a waiting choice stays waiting. */
export function afterSettingsSaved(prev: Settings | undefined, next: Settings, state: State): State {
  if (!prev || prev.origin !== next.origin) return { status: 'ok' };
  if (state.status === 'key-rejected' || state.status === 'error') return { ...state, status: 'ok', message: undefined, running: undefined };
  return state;
}

export function wire(b: Browser, now: () => number = Date.now, schedule: Schedule = timerSchedule): { sync: (t: Trigger) => Promise<void> } {
  let importing = false;
  let applying = false;

  const settings = () => b.storage.get<Settings>('settings');
  const state = async (): Promise<State> => migrate((await b.storage.get<StoredState>('state')) ?? INITIAL);
  const client = (s: Settings | undefined) => (s ? makeClient({ origin: s.origin, key: s.key, fetch: b.fetch }) : undefined);

  async function save(next: State) {
    await b.storage.set('state', next);
    await b.setBadge(describe(next).badge);
  }

  const sync = singleFlight(async (trigger) => {
    const s = await settings();
    const before = await state();
    const choosing = trigger === 'choose-waymark' || trigger === 'choose-mine';
    const acts = s && (choosing ? before.status === 'choice' : before.status !== 'choice' && before.status !== 'key-rejected');
    if (acts) {
      await save({ ...before, running: true });
      await b.storage.set('lastCheckAt', now());
    }
    const next = await runSync({
      client: client(s),
      readTree: () => b.bookmarkTree(),
      applyTree: async (target, menuFolderId) => {
        applying = true; // our own bookmark events must not look like user edits
        try {
          return await applyTree(target, { read: () => b.bookmarkTree(), writer: b.writer }, { ...(menuFolderId && { menuFolderId }) });
        } finally {
          applying = false;
        }
      },
      now: () => new Date(now()),
    }, before, trigger);
    await save({ ...next, running: undefined });
  });

  // A change (re)starts the 3-second timer, with the alarm as a backup.
  let cancelQuick: (() => void) | undefined;
  function pushSoon() {
    b.alarms.create(DEBOUNCE_ALARM, DEBOUNCE_MINUTES);
    cancelQuick?.();
    cancelQuick = schedule(() => {
      cancelQuick = undefined;
      b.alarms.clear(DEBOUNCE_ALARM); // done; the backup isn't needed
      void sync('change');
    }, QUICK_PUSH_MS);
  }
  b.onBookmarksChanged(() => {
    if (!importing && !applying) pushSoon();
  });
  b.onImport(
    () => { importing = true; },
    () => { importing = false; pushSoon(); },
  );
  b.alarms.onAlarm((name) => {
    if (name === DEBOUNCE_ALARM) void sync('change');
  });
  b.onWindowFocused(() => {
    void b.storage.get<number>('lastCheckAt').then((last) => {
      if (shouldCheckOnFocus(now(), last)) return sync('focus');
    });
  });

  // A new install opens the options page, where setup starts. Updates don't.
  b.onInstalled((reason) => {
    if (reason === 'install') b.openOptions();
  });

  // At browser start only the badge is restored (a waiting choice or failing
  // sync stays visible). Nothing syncs at startup.
  b.onStartup(() => {
    void state().then((st) => b.setBadge(describe(st).badge));
  });

  // WayMark's own pages can ask for a sync (History's "Sync this browser
  // now"). The content script is registered for the configured server.
  void settings().then((s) => s && b.registerPageScript(s.origin)).catch(() => {});

  b.onMessage(async (msg: Message, from: Sender) => {
    if (from.page) {
      // From a web page: only the configured server's pages, and only these
      // two requests (specs/bookmark-sync).
      const s = await settings();
      if (!s || from.origin !== s.origin) return { error: 'not allowed' };
      if (msg.type === 'page-hello') return { ok: true };
      if (msg.type !== 'sync-now') return { error: 'not allowed' };
      await sync('sync-now');
      const st = await state();
      return { status: st.status, ...(st.reason && { reason: st.reason }), ...(st.message && { message: st.message }) };
    }
    switch (msg.type) {
      case 'page-hello':
        return { ok: false };
      case 'sync-now':
      case 'choose-waymark':
      case 'choose-mine':
        await sync(msg.type);
        return state();
      case 'save-settings': {
        const next: Settings = { origin: msg.origin, key: msg.key };
        const prev = await settings();
        await b.storage.set('settings', next);
        await save(afterSettingsSaved(prev, next, await state()));
        await b.registerPageScript(next.origin).catch(() => {});
        return { ok: true };
      }
      case 'capture':
        return runCapture(b, () => sync('sync-now'), msg.tabId, msg.save);
      case 'test-connection': {
        const c = client(await settings());
        if (!c) return { kind: 'unreachable', message: 'Save the settings first.' } satisfies Result<never>;
        return c.me();
      }
    }
  });

  return { sync };
}
