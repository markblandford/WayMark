import { test, expect } from '@playwright/test';

test('a removed bookmark with a note goes to Removed, and comes back', async ({ page, request }) => {
  const s = Date.now();
  await page.goto('/devices');
  await page.getByLabel('Name').fill(`Removed ${s}`);
  await page.getByRole('button', { name: 'Create key' }).click();
  const key = (await page.locator('#new-key').textContent())!.trim();
  const auth = { Authorization: `Bearer ${key}` };
  const push = async (edit: (roots: any) => void) => {
    const cur = await (await request.get('/api/ext/tree', { headers: auth })).json();
    edit(cur.roots);
    expect((await request.put('/api/ext/tree', { headers: auth, data: { base: cur.version, roots: cur.roots } })).status()).toBe(200);
  };
  const keep = { type: 'bookmark', title: `Keep me ${s}`, url: `https://keep.example/${s}` };
  const drop = { type: 'bookmark', title: `Drop me ${s}`, url: `https://drop.example/${s}` };
  await push((roots) => roots.toolbar.push(keep, drop));

  // Notes on both pages, then their bookmarks are removed.
  for (const title of [keep.title, drop.title]) {
    await page.goto(`/pages?q=${s}`);
    await page.getByRole('link', { name: title }).click();
    await page.locator('#notes').fill(`zirconium note ${s} for ${title}`);
    await page.getByRole('button', { name: 'Save', exact: true }).click();
  }
  await push((roots) => { roots.toolbar = roots.toolbar.filter((b: any) => !String(b.url ?? '').includes(String(s))); });

  // Pages leaves them out; a search says where they are.
  await page.goto(`/pages?q=zirconium`);
  await expect(page.getByText('No bookmarked pages match this search.')).toBeVisible();
  await page.getByRole('link', { name: /Also \d+ match(es)? in Removed/ }).click();
  await expect(page).toHaveURL(/\/removed\?q=zirconium/);
  const rows = page.locator('#removed tbody tr', { hasText: String(s) });
  await expect(rows).toHaveCount(2);

  // Bookmark one again: back in Pages, and in the Inbox.
  await rows.filter({ hasText: keep.title }).getByRole('button', { name: 'Bookmark again' }).click();
  await expect(page.getByText('Bookmarked again')).toBeVisible();
  const tree = await (await request.get('/api/ext/tree', { headers: auth })).json();
  const inbox = tree.roots.toolbar.find((n: any) => n.type === 'folder' && n.title === 'WayMark Inbox');
  expect(inbox.children.some((b: any) => b.url === keep.url)).toBe(true);
  await page.goto(`/pages?q=${s}`);
  await expect(page.locator('#pages')).toContainText(keep.title);

  // Delete the other, after confirming.
  await page.goto('/removed');
  await page.locator('#removed tbody tr', { hasText: drop.title }).getByRole('link', { name: 'Delete' }).click();
  await expect(page.getByRole('heading', { level: 1 })).toHaveText(`Delete “${drop.title}”?`);
  await page.getByRole('button', { name: 'Delete' }).click();
  await expect(page.getByText('Deleted.')).toBeVisible();
  await expect(page.locator('#removed tbody tr', { hasText: drop.title })).toHaveCount(0);
});
