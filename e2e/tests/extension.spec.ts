import { test as base, expect, chromium, type BrowserContext, type Page, type Worker } from '@playwright/test';
import { join } from 'node:path';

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

const deviceName = `E2E Chromium ${Date.now()}`;
let key = '';

async function bookmarkCount(sw: Worker): Promise<number> {
  return sw.evaluate(async () => {
    const count = (nodes: chrome.bookmarks.BookmarkTreeNode[]): number =>
      nodes.reduce((n, b) => n + 1 + count(b.children ?? []), 0);
    return count(await chrome.bookmarks.getTree());
  });
}

async function currentVersion(page: Page): Promise<number> {
  const res = await page.request.get(`${BASE}/api/ext/tree`, { headers: { Authorization: `Bearer ${key}` } });
  return (await res.json()).version;
}

test('configure the extension and back up bookmarks', async ({ extContext, sw, extensionId }) => {
  const page = await extContext.newPage();

  // A device key for this browser, from the web view.
  await page.goto(`${BASE}/devices`);
  await page.getByLabel('Name').fill(deviceName);
  await page.getByRole('button', { name: 'Create key' }).click();
  key = (await page.locator('#new-key').textContent())!.trim();

  // Settings and Test connection.
  await page.goto(`chrome-extension://${extensionId}/options.html`);
  await page.getByLabel('Server address').fill(BASE);
  await page.getByLabel('Device key').fill(key);
  await page.getByRole('button', { name: 'Save' }).click();
  await expect(page.locator('#message')).toHaveText('Saved.');
  await page.getByRole('button', { name: 'Test connection' }).click();
  await expect(page.locator('#message')).toHaveText('Connected as dev@localhost');

  // The test (not the extension) creates bookmarks, through the extension's own API access.
  await sw.evaluate(async () => {
    const folder = await chrome.bookmarks.create({ parentId: '1', title: 'E2E Work' });
    await chrome.bookmarks.create({ parentId: folder.id, title: 'E2E Go', url: 'https://go.dev/e2e' });
    await chrome.bookmarks.create({ parentId: '2', title: 'E2E Other', url: 'https://other.example/e2e' });
  });

  // Earlier test files already stored versions for the shared dev user, so
  // this new install's first backup pauses; backing up anyway resumes.
  await page.getByRole('button', { name: 'Back up now' }).click();
  await expect(page.locator('#status-headline')).toHaveText('Backup paused');
  await expect(page.locator('#status-detail')).toContainText('already has bookmarks for this account');
  await page.getByRole('button', { name: 'Back up this browser anyway' }).click();
  await expect(page.locator('#status-headline')).toHaveText('Up to date');
  await expect(page.locator('#status-detail')).toContainText('2 bookmarks in 1 folders');

  // The server has the tree, and History names this device.
  const tree = await (await page.request.get(`${BASE}/api/ext/tree`, { headers: { Authorization: `Bearer ${key}` } })).json();
  const work = tree.roots.toolbar.find((n: { title?: string }) => n.title === 'E2E Work');
  expect(work.children[0]).toMatchObject({ type: 'bookmark', title: 'E2E Go', url: 'https://go.dev/e2e' });
  expect(tree.roots.other[0]).toMatchObject({ title: 'E2E Other' });
  await page.goto(`${BASE}/history`);
  await expect(page.getByRole('row').filter({ hasText: `${tree.version} (current)` })).toContainText(deviceName);
});

test('pause after a restore and back up anyway', async ({ extContext, sw, extensionId }) => {
  const page = await extContext.newPage();
  const before = await currentVersion(page);
  const bookmarksBefore = await bookmarkCount(sw);

  // Restore an earlier version in the web view: the server moves on without this browser.
  await page.goto(`${BASE}/history`);
  await page.getByRole('button', { name: `Restore version ${before - 1}` }).click();
  await expect(page.getByRole('status')).toContainText(`as version ${before + 1}`);

  // The next backup pauses, and the browser's bookmarks are untouched.
  const popup = await extContext.newPage();
  await popup.goto(`chrome-extension://${extensionId}/popup.html`);
  await popup.getByRole('button', { name: 'Back up now' }).click();
  await expect(popup.locator('#status-headline')).toHaveText('Backup paused');
  await expect(popup.locator('#status-detail')).toContainText('changed elsewhere');
  expect(await bookmarkCount(sw)).toBe(bookmarksBefore);

  // Backing up anyway puts this browser's tree on top, from this device.
  await popup.getByRole('button', { name: 'Back up this browser anyway' }).click();
  await expect(popup.locator('#status-headline')).toHaveText('Up to date');
  expect(await currentVersion(page)).toBe(before + 2);
  await page.goto(`${BASE}/history`);
  await expect(page.getByRole('row').filter({ hasText: `${before + 2} (current)` })).toContainText(deviceName);
  expect(await bookmarkCount(sw)).toBe(bookmarksBefore);
});
