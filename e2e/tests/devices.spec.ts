import { test, expect } from '@playwright/test';

test('create device key and call /api/ext/me', async ({ page, request }) => {
  const name = `Laptop Firefox ${Date.now()}`;

  await page.goto('/devices');
  await page.getByLabel('Name').fill(name);
  await page.getByRole('button', { name: 'Create key' }).click();

  // The key is shown once, right after it is created.
  const key = (await page.locator('#new-key').textContent())?.trim() ?? '';
  expect(key).toMatch(/^wm_[A-Za-z0-9_-]{43}$/);

  // The extension's copy/paste flow: use the key as a bearer token.
  const me = await request.get('/api/ext/me', { headers: { Authorization: `Bearer ${key}` } });
  expect(me.status()).toBe(200);
  expect(await me.json()).toMatchObject({ email: 'dev@localhost' });

  // After a reload the key is gone for good; the list shows only its prefix.
  await page.goto('/devices');
  await expect(page.getByRole('row', { name })).toBeVisible();
  await expect(page.locator('body')).not.toContainText(key);

  // Revoking stops it working on the next request.
  await page.getByRole('button', { name: `Revoke ${name}` }).click();
  const after = await request.get('/api/ext/me', { headers: { Authorization: `Bearer ${key}` } });
  expect(after.status()).toBe(401);
});
