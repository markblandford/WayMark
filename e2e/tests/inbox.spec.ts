import { test, expect } from '@playwright/test';

test('save to the Inbox from the web view', async ({ page, request }) => {
  const url = `https://inbox-e2e-${Date.now()}.example/`;

  // A pre-filled link only fills in the form.
  await page.goto(`/add?url=${encodeURIComponent(url)}&title=${encodeURIComponent('Inbox E2E')}`);
  await expect(page.getByLabel('URL')).toHaveValue(url);
  await expect(page.getByLabel('Title (optional)')).toHaveValue('Inbox E2E');

  await page.getByRole('button', { name: 'Save to Inbox' }).click();
  await expect(page.getByRole('status').first()).toContainText('Saved to your Inbox as version');

  // The current tree has it at the top of the WayMark Inbox.
  await page.goto('/devices');
  await page.getByLabel('Name').fill(`Inbox check ${Date.now()}`);
  await page.getByRole('button', { name: 'Create key' }).click();
  const key = (await page.locator('#new-key').textContent())!.trim();
  const tree = await (await request.get('/api/ext/tree', { headers: { Authorization: `Bearer ${key}` } })).json();
  const inbox = tree.roots.toolbar.find((n: { title?: string }) => n.title === 'WayMark Inbox');
  expect(inbox.children[0]).toMatchObject({ type: 'bookmark', title: 'Inbox E2E', url });
});
