import { test, expect, chromium } from '@playwright/test';
import { join } from 'node:path';

const BASE = 'http://127.0.0.1:18090';
const EXTENSION = join(import.meta.dirname, '..', '..', 'extension', 'dist', 'chromium-e2e');

// Its own, brand-new browser profile: setup must start from nothing. (The
// other extension journeys share one profile that is already set up.)
test('guided setup to a first sync', async () => {
  const context = await chromium.launchPersistentContext('', {
    channel: 'chromium',
    args: [`--disable-extensions-except=${EXTENSION}`, `--load-extension=${EXTENSION}`],
  });
  try {
    // Installing opens the options page by itself. A new tab starts blank
    // and then navigates, so look at the open tabs until one is the options.
    const findOptions = () => context.pages().find((p) => p.url().endsWith('/options.html'));
    await expect.poll(() => findOptions()?.url() ?? '', { timeout: 15_000 }).toMatch(/\/options\.html$/);
    const options = findOptions()!;
    await options.waitForLoadState();
    const step = (name: string) => options.locator(`li[data-step="${name}"]`);
    await expect(step('server')).toHaveAttribute('data-state', 'current');
    for (const s of ['key', 'save', 'browser-sync', 'first-sync']) await expect(step(s)).toHaveAttribute('data-state', 'locked');

    // 1. Server address unlocks the key step, whose link names this browser.
    await options.getByLabel('Server address').fill(BASE);
    await expect(step('server')).toHaveAttribute('data-state', 'done');
    await expect(step('key')).toHaveAttribute('data-state', 'current');
    const link = options.getByRole('link', { name: 'Open the Devices page' });
    await expect(link).toHaveAttribute('href', `${BASE}/devices?name=Chrome+on+this+computer`);

    // 2. Create a key on the Devices page the link opens.
    const [devices] = await Promise.all([context.waitForEvent('page'), link.click()]);
    await devices.waitForLoadState();
    await expect(devices.getByLabel('Name')).toHaveValue('Chrome on this computer');
    await devices.getByRole('button', { name: 'Create key' }).click();
    const key = (await devices.locator('#new-key').textContent())!.trim();
    await devices.close();

    // 3. Save: the connection is tested by itself.
    await options.getByLabel('Device key').fill(key);
    await options.getByRole('button', { name: 'Save', exact: true }).click();
    await expect(options.locator('#message')).toHaveText('Connected as dev@localhost');
    await expect(step('save')).toHaveAttribute('data-state', 'done');
    await expect(step('first-sync')).toHaveAttribute('data-state', 'current'); // not blocked by step 4

    // 4. The browser-sync step is advice, ticked by hand.
    await options.getByLabel('Done').check();
    await expect(step('browser-sync')).toHaveAttribute('data-state', 'done');

    // 5. Both sides first: WayMark has bookmarks from earlier tests; this
    // new browser has none, so "Use WayMark's" is suggested and preselected.
    const preview = options.locator('#first-sync-preview');
    await expect(preview).toContainText(/WayMark has [\d,]+ bookmarks?, last changed .+ from /);
    await expect(preview).toContainText('This browser has 0 bookmarks.');
    await expect(options.locator('.suggested[data-for="waymark"]')).toBeVisible();
    await expect(options.getByRole('radio', { name: /Use WayMark's bookmarks/ })).toBeChecked();
    await options.getByRole('button', { name: 'Start first sync' }).click();
    await expect(options.locator('#first-sync-message')).toHaveText('Done: this browser is in sync with WayMark.');

    // Setup folds away into a summary.
    await expect(options.locator('#setup-done')).toBeVisible();
    await expect(options.locator('#setup-done-text')).toHaveText(`Connected to ${BASE} as dev@localhost.`);
    await expect(options.locator('#setup')).not.toHaveAttribute('open');
  } finally {
    await context.close();
  }
});
