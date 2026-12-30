import { test, expect } from '@playwright/test';

test('add a note and tags to a page', async ({ page, request }) => {
  const stamp = Date.now();
  const url = `https://pages-e2e-${stamp}.example/article`;

  // A device pushes a tree with the bookmark in two folders.
  await page.goto('/devices');
  await page.getByLabel('Name').fill(`Pages E2E ${stamp}`);
  await page.getByRole('button', { name: 'Create key' }).click();
  const key = (await page.locator('#new-key').textContent())!.trim();
  const auth = { Authorization: `Bearer ${key}` };
  const cur = await (await request.get('/api/ext/tree', { headers: auth })).json();
  cur.roots.toolbar.push({ type: 'folder', title: `E2E ${stamp}`, children: [{ type: 'bookmark', title: `Article ${stamp}`, url }] });
  cur.roots.other.push({ type: 'bookmark', title: 'Same article', url: `${url}?utm_source=newsletter` });
  const pushed = await request.put('/api/ext/tree', { headers: auth, data: { base: cur.version, roots: cur.roots } });
  expect(pushed.status()).toBe(200);

  // One page, listed in both folders.
  await page.goto('/pages');
  await page.getByRole('link', { name: `Article ${stamp}` }).click();
  await expect(page.getByText(`Bookmarked in: Toolbar › E2E ${stamp}; Other bookmarks`)).toBeVisible();

  // Notes (plain text, links clickable) and tags.
  await page.getByLabel('Notes').fill('**Worth reading** https://go.dev/doc\nsecond line');
  await page.getByText('Tags (optional)').click(); // tags are secondary: folded away until used
  await page.getByLabel('Tags').fill(` E2E-${stamp}, reading ,READING`);
  await page.getByRole('button', { name: 'Save' }).click();
  await expect(page.getByRole('status')).toHaveText('Saved.');
  await expect(page.locator('.notes')).toContainText('**Worth reading**');
  await expect(page.locator('.notes').getByRole('link', { name: 'https://go.dev/doc' })).toBeVisible();
  await expect(page.getByLabel('Tags')).toHaveValue(`E2E-${stamp}, reading`);

  // Filter by tag, ignoring case.
  await page.goto(`/pages?tag=e2e-${stamp}`);
  await expect(page.locator('#pages tbody tr')).toHaveCount(1);
  await expect(page.locator('#pages')).toContainText(`Article ${stamp}`);
});
