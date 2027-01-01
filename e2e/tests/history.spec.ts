import { test, expect, type APIRequestContext } from '@playwright/test';

const tree = (title: string) => ({
  toolbar: [{ type: 'folder', title: 'Work', children: [{ type: 'bookmark', title, url: `https://example.com/${encodeURIComponent(title)}` }] }],
  menu: [],
  other: [],
  mobile: [],
});

async function push(request: APIRequestContext, key: string, base: number, title: string) {
  const res = await request.put('/api/ext/tree', {
    headers: { Authorization: `Bearer ${key}` },
    data: { base, roots: tree(title) },
  });
  expect(res.status()).toBe(200);
  return (await res.json()).version as number;
}

test('restore an earlier tree version', async ({ page, request }) => {
  // The dev test user is shared across tests, so work relative to whatever
  // version is current rather than assuming an empty history.
  await page.goto('/devices');
  await page.getByLabel('Name').fill(`History test ${Date.now()}`);
  await page.getByRole('button', { name: 'Create key' }).click();
  const key = (await page.locator('#new-key').textContent())!.trim();
  const auth = { Authorization: `Bearer ${key}` };

  const start = (await (await request.get('/api/ext/tree', { headers: auth })).json()).version as number;
  const good = `Good ${Date.now()}`;
  const v1 = await push(request, key, start, good);
  const v2 = await push(request, key, v1, `Wiped ${Date.now()}`);

  await page.goto('/history');
  await page.getByRole('button', { name: `Restore version ${v1}` }).click();

  const v3 = v2 + 1;
  await expect(page.getByRole('status').first()).toContainText(`Restored version ${v1} as version ${v3}`);
  const row = page.getByRole('row').filter({ hasText: `${v3} (current)` });
  await expect(row).toContainText(`restored from version ${v1}`);

  const pulled = await request.get('/api/ext/tree', { headers: auth });
  const body = await pulled.json();
  expect(body.version).toBe(v3);
  expect(body.roots.toolbar[0].children[0].title).toBe(good);
});
