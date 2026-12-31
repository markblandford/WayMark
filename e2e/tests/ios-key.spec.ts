import { test, expect } from '@playwright/test';

// The key an iOS Shortcut uses (docs/ios.md): created as Inbox only on
// Devices, it saves to the Inbox and can do nothing else.
test('an Inbox-only key saves to the Inbox but cannot read the bookmarks', async ({ page, request }) => {
  const name = `iPhone Shortcut ${Date.now()}`;
  await page.goto('/devices');
  await page.getByLabel('Name').fill(name);
  await page.getByRole('radio', { name: /Inbox only/ }).check();
  await page.getByRole('button', { name: 'Create key' }).click();
  await expect(page.locator('#new-key-panel')).toContainText('Save to WayMark Shortcut');
  const key = (await page.locator('#new-key').textContent())!.trim();
  await page.goto('/devices');
  await expect(page.getByRole('row', { name: new RegExp(name) })).toContainText('Inbox only');

  const auth = { Authorization: `Bearer ${key}` };
  const url = `https://ios-e2e-${Date.now()}.example/`;
  const saved = await request.post('/api/ext/inbox', { headers: auth, data: { url, title: 'From an iPhone' } });
  expect(saved.status()).toBe(201);
  expect(await saved.json()).toMatchObject({ added: true });

  const again = await request.post('/api/ext/inbox', { headers: auth, data: { url } });
  expect(await again.json()).toMatchObject({ added: false, reason: 'already-in-inbox' });

  const tree = await request.get('/api/ext/tree', { headers: auth });
  expect(tree.status()).toBe(403);
  expect(await tree.json()).toEqual({ error: 'This key can only save to the Inbox', reason: 'inbox-only-key' });
});
