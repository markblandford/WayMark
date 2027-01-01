import { test as base, expect, chromium, type BrowserContext, type Page, type Worker } from '@playwright/test';
import { join } from 'node:path';
import { DatabaseSync } from 'node:sqlite';

const BASE = 'http://127.0.0.1:18090';
const EXTENSION = join(import.meta.dirname, '..', '..', 'extension', 'dist', 'chromium-e2e');

// One browser profile with the extension, shared by the tests in this file
// (they run in order and build on each other).
const test = base.extend<{}, { extContext: BrowserContext; sw: Worker; extensionId: string }>({
  extContext: [async ({}, use) => {
    const context = await chromium.launchPersistentContext('', {
      channel: 'chromium', // the full Chromium build, which supports extensions headless
      args: [`--disable-extensions-except=${EXTENSION}`, `--load-extension=${EXTENSION}`],
    });
    // Installing opens the options page (guided setup). Wait for that tab and
    // close it, so it can't take over a tab a test is navigating.
    for (let i = 0; i < 50; i++) {
      const options = context.pages().find((p) => p.url().endsWith('/options.html'));
      if (options) {
        await options.close();
        break;
      }
      await new Promise((r) => setTimeout(r, 100));
    }
    await use(context);
    await context.close();
  }, { scope: 'worker' }],
  sw: [async ({ extContext }, use) => {
    const sw = extContext.serviceWorkers()[0] ?? (await extContext.waitForEvent('serviceworker'));
    await use(sw);
  }, { scope: 'worker' }],
  extensionId: [async ({ sw }, use) => {
    await use(new URL(sw.url()).host);
  }, { scope: 'worker' }],
});
test.describe.configure({ mode: 'serial' });

const stamp = Date.now();
const deviceName = `E2E Chromium ${stamp}`;
let key = ''; // this browser's key
let otherKey = ''; // "another device"

type Flat = { id: string; title: string; url?: string; parent?: string };

/** Every bookmark and folder in the browser, flattened. */
async function bookmarks(sw: Worker): Promise<Flat[]> {
  return sw.evaluate(async () => {
    const out: { id: string; title: string; url?: string; parent?: string }[] = [];
    const walk = (ns: chrome.bookmarks.BookmarkTreeNode[]) => ns.forEach((n) => {
      out.push({ id: n.id, title: n.title, url: n.url, parent: n.parentId });
      walk(n.children ?? []);
    });
    walk(await chrome.bookmarks.getTree());
    return out;
  });
}

async function serverTree(page: Page, k = key) {
  const res = await page.request.get(`${BASE}/api/ext/tree`, { headers: { Authorization: `Bearer ${k}` } });
  return res.json();
}

/** "Another device" pushes the server's current tree after edit(roots). */
async function pushFromOtherDevice(page: Page, edit: (roots: any) => void) {
  const cur = await serverTree(page, otherKey);
  edit(cur.roots);
  const res = await page.request.put(`${BASE}/api/ext/tree`, {
    headers: { Authorization: `Bearer ${otherKey}` },
    data: { base: cur.version, roots: cur.roots },
  });
  expect(res.status()).toBe(200);
  return (await res.json()).version as number;
}

async function newKey(page: Page, name: string): Promise<string> {
  await page.goto(`${BASE}/devices`);
  await page.getByLabel('Name').fill(name);
  await page.getByRole('button', { name: 'Create key' }).click();
  return (await page.locator('#new-key').textContent())!.trim();
}

async function syncNow(page: Page, extensionId: string, timeout?: number): Promise<Page> {
  if (!page.url().startsWith(`chrome-extension://${extensionId}/popup.html`)) {
    await page.goto(`chrome-extension://${extensionId}/popup.html`);
  }
  // Sync now is inside the popup's Sync section, which is one closed line
  // unless the user must act: open it first, as a user would.
  if (!(await page.locator('#sync').evaluate((d) => (d as HTMLDetailsElement).open))) {
    await page.locator('#sync-line').click();
  }
  await page.getByRole('button', { name: 'Sync now' }).click({ timeout });
  return page;
}

test('first sync keeps this browser\'s bookmarks', async ({ extContext, sw, extensionId }) => {
  const page = await extContext.newPage();
  key = await newKey(page, deviceName);
  otherKey = await newKey(page, `E2E other device ${stamp}`);

  await page.goto(`chrome-extension://${extensionId}/options.html`);
  await page.getByLabel('Server address').fill(BASE);
  await page.getByLabel('Device key').fill(key);
  await page.getByRole('button', { name: 'Save', exact: true }).click();
  // Saving tests the connection by itself.
  await expect(page.locator('#message')).toHaveText('Connected as dev@localhost');

  await sw.evaluate(async () => {
    const folder = await chrome.bookmarks.create({ parentId: '1', title: 'E2E Work' });
    await chrome.bookmarks.create({ parentId: folder.id, title: 'E2E Go', url: 'https://go.dev/e2e' });
    await chrome.bookmarks.create({ parentId: '2', title: 'E2E Other', url: 'https://other.example/e2e' });
  });

  // Earlier test files stored versions for the shared dev user: first sync asks.
  await page.getByRole('button', { name: 'Sync now' }).click();
  await expect(page.locator('#status-headline')).toHaveText('Choose which bookmarks to keep');
  await expect(page.locator('#status-detail')).toContainText('already has bookmarks for this account');
  await page.getByRole('button', { name: "Keep this browser's" }).click();
  await expect(page.locator('#status-headline')).toHaveText('Up to date');

  const tree = await serverTree(page);
  const work = tree.roots.toolbar.find((n: { title?: string }) => n.title === 'E2E Work');
  expect(work.children[0]).toMatchObject({ type: 'bookmark', title: 'E2E Go', url: 'https://go.dev/e2e' });
  await page.goto(`${BASE}/history`);
  await expect(page.getByRole('row').filter({ hasText: `${tree.version} (current)` })).toContainText(deviceName);
});

test('another device\'s change arrives on Sync now', async ({ extContext, sw, extensionId }) => {
  const page = await extContext.newPage();
  const before = await bookmarks(sw);
  await pushFromOtherDevice(page, (r) => r.toolbar.push({ type: 'bookmark', title: 'From other device', url: 'https://other-device.example/' }));

  const popup = await syncNow(await extContext.newPage(), extensionId);
  await expect(popup.locator('#status-headline')).toHaveText('Up to date');
  const after = await bookmarks(sw);
  expect(after.some((b) => b.title === 'From other device')).toBe(true);
  // Everything that was already there kept its identity.
  for (const b of before) expect(after.find((a) => a.id === b.id)?.title).toBe(b.title);
});

test('a restore in History reaches the browser', async ({ extContext, sw, extensionId }) => {
  const page = await extContext.newPage();
  const { version } = await serverTree(page);
  await page.goto(`${BASE}/history`);
  await page.getByRole('button', { name: `Restore version ${version - 1}`, exact: true }).click();
  await expect(page.getByRole('status').first()).toContainText(`as version ${version + 1}`);

  const popup = await syncNow(await extContext.newPage(), extensionId);
  await expect(popup.locator('#status-headline')).toHaveText('Up to date');
  expect((await bookmarks(sw)).some((b) => b.title === 'From other device')).toBe(false);
  await expect(popup.locator('#status-detail')).toContainText(`version ${version + 1}`);
});

test('conflict: use WayMark\'s saves a snapshot', async ({ extContext, sw, extensionId }) => {
  const page = await extContext.newPage();
  await sw.evaluate(() => chrome.bookmarks.create({ parentId: '1', title: 'Local conflict', url: 'https://local-conflict.example/' }));
  await pushFromOtherDevice(page, (r) => r.toolbar.push({ type: 'bookmark', title: 'Remote conflict', url: 'https://remote-conflict.example/' }));

  const popup = await syncNow(await extContext.newPage(), extensionId);
  await expect(popup.locator('#status-headline')).toHaveText('Choose which bookmarks to keep');
  await expect(popup.locator('#status-detail')).toContainText('changed both here and elsewhere');
  await popup.getByRole('button', { name: "Use WayMark's bookmarks" }).click();
  await expect(popup.locator('#status-headline')).toHaveText('Up to date');

  const titles = (await bookmarks(sw)).map((b) => b.title);
  expect(titles).toContain('Remote conflict');
  expect(titles).not.toContain('Local conflict');
  await page.goto(`${BASE}/history`);
  const snapshots = page.locator('#snapshots');
  await expect(snapshots).toContainText(deviceName);
  await expect(snapshots).toContainText("before resolving a conflict in WayMark's favour");
});

test('Firefox menu and separators survive Chromium', async ({ extContext, sw, extensionId }) => {
  const page = await extContext.newPage();
  await pushFromOtherDevice(page, (r) => {
    r.menu = [{ type: 'bookmark', title: 'Menu item', url: 'https://menu.example/' }, { type: 'separator' }];
    r.toolbar.push({ type: 'separator' });
  });
  const popup = await syncNow(await extContext.newPage(), extensionId);
  await expect(popup.locator('#status-headline')).toHaveText('Up to date');

  const all = await bookmarks(sw);
  const otherChildren = all.filter((b) => b.parent === '2');
  const menuFolder = otherChildren[otherChildren.length - 1]!;
  expect(menuFolder.title).toBe('Bookmarks Menu');
  expect(all.filter((b) => b.parent === menuFolder.id).map((b) => b.title)).toEqual(['Menu item', '────────']);
  expect(all.some((b) => b.parent === '1' && b.url === 'about:blank#waymark-separator')).toBe(true);

  // An unrelated edit, pushed from Chromium, keeps the menu and separators.
  await sw.evaluate(() => chrome.bookmarks.create({ parentId: '1', title: 'Unrelated', url: 'https://unrelated.example/' }));
  await syncNow(popup, extensionId);
  await expect(popup.locator('#status-headline')).toHaveText('Up to date');
  const tree = await serverTree(page);
  expect(tree.roots.menu).toEqual([{ type: 'bookmark', title: 'Menu item', url: 'https://menu.example/', added: expect.any(String) }, { type: 'separator' }]);
  expect(tree.roots.toolbar.some((n: { type: string }) => n.type === 'separator')).toBe(true);
  expect(tree.roots.other.some((n: { title?: string }) => n.title === 'Bookmarks Menu')).toBe(false);
});

test('an Inbox save reaches the browser', async ({ extContext, sw, extensionId }) => {
  const page = await extContext.newPage();
  const res = await page.request.post(`${BASE}/api/ext/inbox`, {
    headers: { Authorization: `Bearer ${otherKey}` },
    data: { url: 'https://saved-from-phone.example/', title: 'Saved from phone' },
  });
  expect(res.status()).toBe(201);

  const popup = await syncNow(await extContext.newPage(), extensionId);
  await expect(popup.locator('#status-headline')).toHaveText('Up to date');
  const all = await bookmarks(sw);
  const bar = all.filter((b) => b.parent === '1');
  expect(bar[0]!.title).toBe('WayMark Inbox');
  expect(all.filter((b) => b.parent === bar[0]!.id).map((b) => b.title)).toEqual(['Saved from phone']);
});

test('options recommend turning off browser bookmark sync', async ({ extContext, extensionId }) => {
  const page = await extContext.newPage();
  await page.goto(`chrome-extension://${extensionId}/options.html`);
  await expect(page.locator('#browser-sync-tip')).toContainText("turn off your browser's own bookmark sync");
});

test('omnibox is registered and suggests pages', async ({ sw, page }) => {
  expect(await sw.evaluate(() => chrome.runtime.getManifest().omnibox?.keyword)).toBe('wm');

  const url = `https://omnibox.example/e2e-${stamp}`;
  await pushFromOtherDevice(page, (roots) => {
    roots.other.push({ type: 'bookmark', title: `Omnibox target ${stamp}`, url });
  });

  type Hook = { changed(text: string, suggest: (s: unknown[]) => void): void; line: string };
  const suggestFor = (q: string) => sw.evaluate((q) => new Promise<{ suggestions: unknown[]; line: string }>((resolve) => {
    const o = (globalThis as { waymarkOmnibox?: Hook }).waymarkOmnibox!;
    o.changed(q, (suggestions) => resolve({ suggestions, line: o.line }));
  }), q);

  const found = await suggestFor(`omnibox ${stamp}`);
  expect(found.suggestions).toEqual([{ content: url, description: expect.stringContaining('<match>Omnibox</match> target') }]);
  expect(found.line).toContain('Search WayMark for');

  const none = await suggestFor(`nomatch${stamp}`);
  expect(none.suggestions).toEqual([]);
  expect(none.line).toContain('No WayMark pages match');
});

test('save page captures it', async ({ extContext, sw, page }) => {
  const word = `zymurgy${stamp}`;
  const url = `https://capture.example/article-${stamp}`;
  // A small article page, served by the test itself (no internet).
  const article = await extContext.newPage();
  await article.route(url, (route) => route.fulfill({
    contentType: 'text/html',
    body: `<!doctype html><html><head><title>Capture article ${stamp}</title></head><body>
      <nav>Home | About | Contact</nav>
      <article><h1>Capture article ${stamp}</h1>
      ${'<p>Brewing is an old craft with many steps, and this paragraph exists to give Readability enough text to work with. </p>'.repeat(6)}
      <p>The study of fermentation is called ${word}, which is the word this test searches for.</p></article>
      <footer>Copyright notice</footer></body></html>`,
  }));
  await article.goto(url);
  await article.bringToFront();
  const tabId = await sw.evaluate(async (u) => (await chrome.tabs.query({ url: u }))[0]!.id!, url);

  type Reply = { kind: string; link?: string; saved?: boolean; message?: string };
  const capture = (save: boolean) => sw.evaluate(([id, s]) =>
    (globalThis as { waymarkCapture?: (t: number, s: boolean) => Promise<unknown> }).waymarkCapture!(id, s) as Promise<Reply>, [tabId, save] as const);

  // Save page: Inbox + capture, and the bookmark comes down to the browser.
  const saved = await capture(true);
  expect(saved).toMatchObject({ kind: 'ok', saved: true });
  await expect.poll(async () => (await bookmarks(sw)).some((b) => b.url === url), { timeout: 15_000 }).toBe(true);

  // Pages shows the thumbnail; the page view the image, saved by the user.
  await page.goto(`${BASE}/pages?q=${word}`);
  const row = page.locator('#pages tbody tr', { hasText: `Capture article ${stamp}` });
  await expect(row).toHaveCount(1);
  await expect(row.locator('img.thumb')).toHaveJSProperty('naturalWidth', 160);
  await expect(row).toContainText('Page text:');
  await page.goto(saved.link!);
  await expect(page.locator('figure.capture img')).toHaveJSProperty('naturalWidth', 500);
  await expect(page.locator('figure.capture figcaption')).toContainText('Saved by you');
  await expect(page.getByText('Copyright notice')).toHaveCount(0);

  // Update page captures again, without another Inbox save.
  expect(await capture(false)).toMatchObject({ kind: 'ok', saved: false });
  await article.close();
});

test('the popup fills in its capture section as soon as it opens', async ({ extContext, extensionId }) => {
  // Opened as a tab, the popup's own page is the active tab: it can't be
  // captured, which the section must say at once, without any sync first.
  const popup = await extContext.newPage();
  await popup.goto(`chrome-extension://${extensionId}/popup.html`);
  await expect(popup.locator('#capture-result')).toHaveText('Pages like this can’t be captured.');
  await expect(popup.locator('#capture-btn')).toBeHidden();
  // No note or tags on such a page; the sync status is one closed line.
  await expect(popup.locator('#note-section')).toBeHidden();
  await expect(popup.locator('#sync-line')).not.toBeEmpty();
  await expect(popup.locator('#sync-now')).toBeHidden();
  await popup.locator('#sync-line').click();
  await expect(popup.locator('#sync-now')).toBeVisible();
  // This page, then the note area, then sync.
  const top = (sel: string) => popup.locator(sel).evaluate((e) => e.getBoundingClientRect().top);
  expect(await top('#page')).toBeLessThan(await top('#sync'));
  await popup.close();
});

test('popup shows the note and opens WayMark to edit it', async ({ extContext, extensionId, sw, page }) => {
  const url = `https://notes.example/page-${stamp}`;
  const title = `Notes page ${stamp}`;
  const site = await extContext.newPage();
  await site.route(url, (route) => route.fulfill({ contentType: 'text/html', body: `<title>${title}</title><p>Hello</p>` }));
  await site.goto(url);
  const tabId = await sw.evaluate(async (u) => (await chrome.tabs.query({ url: u }))[0]!.id!, url);
  // Bookmarked just now in the browser: the popup sends it to WayMark itself.
  await sw.evaluate(async ([u, t]) => { await chrome.bookmarks.create({ parentId: '1', title: t, url: u }); }, [url, title] as const);

  const openPopup = async () => {
    const p = await extContext.newPage();
    await p.goto(`chrome-extension://${extensionId}/popup.html?tab=${tabId}`);
    await expect(p.locator('#note-section')).toBeVisible({ timeout: 15_000 });
    return p;
  };

  // No note yet: "Add note" opens the page in WayMark with the note focused.
  let popup = await openPopup();
  await expect(popup.locator('#edit-note')).toHaveText('Add note');
  await expect(popup.locator('#tags-line')).toHaveText('No tags');
  const [editTab] = await Promise.all([extContext.waitForEvent('page'), popup.locator('#edit-note').click()]);
  await editTab.waitForLoadState();
  expect(editTab.url()).toMatch(/\/pages\/\d+\?edit=note$/);
  await expect(editTab.locator('#notes')).toBeFocused();
  // Write a long note and a tag there.
  const longNote = Array.from({ length: 12 }, (_, i) => `Line ${i + 1} of the note`).join('\n');
  await editTab.locator('#notes').fill(longNote);
  await editTab.getByText('Tags (optional)').click();
  await editTab.getByLabel('Tags').fill('books');
  await editTab.getByRole('button', { name: 'Save' }).click();
  await editTab.close();
  await popup.close();

  // The popup shows them read-only: a preview, Show all grows the popup.
  popup = await openPopup();
  await expect(popup.locator('#edit-note')).toHaveText('Edit note');
  await expect(popup.locator('#tags-line')).toHaveText('Tags: books');
  await expect(popup.locator('#note-text')).toHaveText(/^Line 1 of the note\nLine 2[\s\S]*Line 4 of the note$/);
  // The content's own height: a real popup is sized to it (opened as a tab
  // in this test, the document is at least the window's height).
  const contentHeight = () => popup.evaluate(() => document.body.getBoundingClientRect().height);
  const before = await contentHeight();
  await popup.getByRole('button', { name: 'Show all' }).click();
  await expect(popup.locator('#note-text')).toContainText('Line 12 of the note');
  expect(await contentHeight()).toBeGreaterThan(before);
  await expect(popup.locator('textarea')).toHaveCount(0);

  // Edit tags opens the tags section, focused.
  const [tagsTab] = await Promise.all([extContext.waitForEvent('page'), popup.locator('#edit-tags').click()]);
  await tagsTab.waitForLoadState();
  await expect(tagsTab.getByLabel('Tags')).toBeFocused();
  await tagsTab.close();
  await popup.close();
  await site.close();
});

test('the popup and options follow the system colour scheme', async ({ extContext, extensionId }) => {
  for (const file of ['popup.html', 'options.html']) {
    const p = await extContext.newPage();
    for (const [scheme, dark] of [['light', false], ['dark', true]] as const) {
      await p.emulateMedia({ colorScheme: scheme });
      await p.goto(`chrome-extension://${extensionId}/${file}`);
      const bg = await p.evaluate(() => getComputedStyle(document.body).backgroundColor);
      const [r, g, b] = bg.match(/\d+/g)!.map(Number);
      const light = (r! + g! + b!) / 3 > 128;
      expect(light, `${file} in ${scheme} mode: ${bg}`).toBe(!dark);
    }
    await expect(p.locator('svg.icon').first()).toBeAttached();
    await p.close();
  }
  // The options control is announced by name.
  const popup = await extContext.newPage();
  await popup.goto(`chrome-extension://${extensionId}/popup.html`);
  await expect(popup.getByRole('button', { name: 'Options' })).toBeVisible();
  await popup.close();
});


/** A restore from a backup, as docs/deploy.md describes: the dev user's
 *  history is cut back to `keep` versions, straight in the e2e database. */
function restoreBackup(keep: number) {
  const db = new DatabaseSync(join(import.meta.dirname, '..', '.data', 'waymark.db'));
  try {
    db.prepare(`DELETE FROM tree_versions WHERE version > ? AND user_id = (SELECT id FROM users WHERE email = 'dev@localhost')`).run(keep);
  } finally {
    db.close();
  }
}

test('after a restore from a backup, the browser asks instead of taking the older bookmarks', async ({ extContext, sw, extensionId }) => {
  const page = await extContext.newPage();
  // Two more versions from another device, synced here.
  await pushFromOtherDevice(page, (r) => r.toolbar.push({ type: 'bookmark', title: 'Before backup', url: 'https://before-backup.example/' }));
  const backupAt = (await serverTree(page)).version as number;
  await pushFromOtherDevice(page, (r) => r.toolbar.push({ type: 'bookmark', title: 'After backup', url: 'https://after-backup.example/' }));
  const popup = await syncNow(await extContext.newPage(), extensionId);
  await expect(popup.locator('#status-headline')).toHaveText('Up to date');
  expect((await bookmarks(sw)).map((b) => b.title)).toContain('After backup');

  restoreBackup(backupAt);
  const before = (await bookmarks(sw)).map((b) => b.title).sort();
  // The extension's own background check may notice the restore before we
  // select Sync now; it then asks at once, and Sync now is hidden. Either
  // way it must end up asking.
  const asking = popup.locator('#status-headline', { hasText: 'Choose which bookmarks to keep' });
  await expect(async () => {
    if (!(await asking.isVisible())) await syncNow(popup, extensionId, 1_000);
    await expect(asking).toBeVisible({ timeout: 2_000 });
  }).toPass({ timeout: 15_000 });
  await expect(popup.locator('#status-detail')).toContainText('restored from a backup or reset');
  expect((await bookmarks(sw)).map((b) => b.title).sort(), 'nothing changed before choosing').toEqual(before);

  await page.goto(`${BASE}/history`);
  const snapshotsBefore = await page.locator('#snapshots tbody tr').count();
  await popup.getByRole('button', { name: "Use WayMark's bookmarks" }).click();
  await expect(popup.locator('#status-headline')).toHaveText('Up to date');
  const titles = (await bookmarks(sw)).map((b) => b.title);
  expect(titles).toContain('Before backup');
  expect(titles).not.toContain('After backup');
  await page.reload();
  await expect(page.locator('#snapshots tbody tr')).toHaveCount(snapshotsBefore + 1);
});

test('after a restore in History, "Sync this browser now" brings it to this browser', async ({ extContext, sw, extensionId }) => {
  const page = await extContext.newPage();
  // Start in step: a new bookmark from another device, synced here.
  await pushFromOtherDevice(page, (r) => r.toolbar.push({ type: 'bookmark', title: 'Before sync button', url: 'https://before-sync-button.example/' }));
  const popup = await syncNow(await extContext.newPage(), extensionId);
  await expect(popup.locator('#status-headline')).toHaveText('Up to date');
  await pushFromOtherDevice(page, (r) => r.toolbar.push({ type: 'bookmark', title: 'Undo me', url: 'https://undo-me.example/' }));
  await syncNow(popup, extensionId);
  await expect(popup.locator('#status-headline')).toHaveText('Up to date');
  expect((await bookmarks(sw)).map((b) => b.title)).toContain('Undo me');

  // Restore the version before "Undo me", then sync this browser from History.
  const before = (await serverTree(page)).version - 1;
  await page.goto(`${BASE}/history`);
  await page.getByRole('button', { name: `Restore version ${before}` }).click();
  const sync = page.getByRole('button', { name: 'Sync this browser now' });
  await expect(sync).toBeVisible();
  await sync.click();
  await expect(page.locator('#sync-browser-result')).toHaveText('This browser now has the restored bookmarks.');
  expect((await bookmarks(sw)).map((b) => b.title)).not.toContain('Undo me');

  // With a change of its own, the browser asks instead, and nothing changes.
  await sw.evaluate(() => chrome.bookmarks.create({ parentId: '1', title: 'Local before restore', url: 'https://local-before-restore.example/' }));
  const titles = (await bookmarks(sw)).map((b) => b.title).sort();
  const again = (await serverTree(page)).version - 1;
  await page.goto(`${BASE}/history`);
  await page.getByRole('button', { name: `Restore version ${again}` }).click();
  await page.getByRole('button', { name: 'Sync this browser now' }).click();
  await expect(page.locator('#sync-browser-result')).toHaveText(
    'This browser has changes of its own. Open the WayMark extension to choose which bookmarks to keep.');
  expect((await bookmarks(sw)).map((b) => b.title).sort()).toEqual(titles);
  // Leave things tidy for any later test: take WayMark's.
  await popup.goto(`chrome-extension://${extensionId}/popup.html`);
  await popup.getByRole('button', { name: "Use WayMark's bookmarks" }).click();
  await expect(popup.locator('#status-headline')).toHaveText('Up to date');
});

test("addresses Chromium rewrites sync, and WayMark keeps Firefox's spellings", async ({ extContext, sw, extensionId }) => {
  const page = await extContext.newPage();
  // Another device (Firefox) saved addresses in spellings Chromium rewrites.
  const spelled = ['https://Example.com/Path', 'https://example.com/a b', 'about:config'];
  await pushFromOtherDevice(page, (r) => r.toolbar.push({
    type: 'folder', title: 'Firefox spellings',
    children: spelled.map((url, i) => ({ type: 'bookmark', title: `Spelled ${i}`, url })),
  }));
  const popup = await syncNow(await extContext.newPage(), extensionId);
  await expect(popup.locator('#status-headline')).toHaveText('Up to date');
  const stored = (await bookmarks(sw)).filter((b) => b.title.startsWith('Spelled ')).map((b) => b.url);
  expect(stored).toEqual(['https://example.com/Path', 'https://example.com/a%20b', 'chrome://config/']);

  // A change in Chromium is sent with Firefox's spellings intact.
  await sw.evaluate(() => chrome.bookmarks.create({ parentId: '1', title: 'Added in Chromium', url: 'https://added-in-chromium.example/' }));
  await syncNow(popup, extensionId);
  await expect(popup.locator('#status-headline')).toHaveText('Up to date');
  const tree = JSON.stringify((await serverTree(page)).roots);
  expect(tree).toContain('Added in Chromium');
  for (const url of spelled) expect(tree).toContain(JSON.stringify(url));
  expect(tree).not.toContain('chrome://config');
});

test('Mobile bookmarks sync into Chromium without a Mobile folder, and back', async ({ extContext, sw, extensionId }) => {
  const page = await extContext.newPage();
  // Desktop Chromium has no Mobile bookmarks root.
  const roots = await sw.evaluate(async () => (await chrome.bookmarks.getTree())[0]!.children!.map((c) => c.folderType));
  expect(roots).not.toContain('mobile');

  await pushFromOtherDevice(page, (r) => { r.mobile.push({ type: 'bookmark', title: 'From a phone', url: 'https://from-a-phone.example/' }); });
  const popup = await syncNow(await extContext.newPage(), extensionId);
  await expect(popup.locator('#status-headline')).toHaveText('Up to date');
  const other = await sw.evaluate(async () => (await chrome.bookmarks.getChildren('2')).map((c) => ({ id: c.id, title: c.title })));
  const standIn = other[other.length - 1]!;
  expect(standIn.title).toBe('Mobile bookmarks');
  const inside = await sw.evaluate(async (id) => (await chrome.bookmarks.getChildren(id)).map((c) => c.title), standIn.id);
  expect(inside).toContain('From a phone');

  // A bookmark added there is sent to WayMark's Mobile bookmarks.
  await sw.evaluate((id) => chrome.bookmarks.create({ parentId: id, title: 'Added to Mobile in Chromium', url: 'https://added-mobile.example/' }), standIn.id);
  await syncNow(popup, extensionId);
  await expect(popup.locator('#status-headline')).toHaveText('Up to date');
  const tree = (await serverTree(page)).roots;
  expect(JSON.stringify(tree.mobile)).toContain('Added to Mobile in Chromium');
  expect(JSON.stringify(tree.other)).not.toContain('"Mobile bookmarks"');
});
