import { test, expect } from '@playwright/test';

test('filter pages by label and domain, then browse', async ({ page, request }) => {
  const s = Date.now();
  const top = `Labels E2E ${s}`;

  // Push a tree: top › Go has a go.dev page; top has an example.com page.
  await page.goto('/devices');
  await page.getByLabel('Name').fill(`Labels ${s}`);
  await page.getByRole('button', { name: 'Create key' }).click();
  const key = (await page.locator('#new-key').textContent())!.trim();
  const auth = { Authorization: `Bearer ${key}` };
  const cur = await (await request.get('/api/ext/tree', { headers: auth })).json();
  cur.roots.toolbar.push({ type: 'folder', title: top, children: [
    { type: 'folder', title: 'Go', children: [{ type: 'bookmark', title: `GoDoc ${s}`, url: `https://go.dev/e2e-${s}` }] },
    { type: 'bookmark', title: `Plan ${s}`, url: `https://example.com/e2e-${s}` },
  ] });
  expect((await request.put('/api/ext/tree', { headers: auth, data: { base: cur.version, roots: cur.roots } })).status()).toBe(200);

  // Label from the sidebar (includes sub-folders).
  await page.goto('/pages');
  await page.locator('#sidebar').getByRole('link', { name: top, exact: true }).click();
  await expect(page.locator('#pages tbody tr')).toHaveCount(2);
  await expect(page.getByRole('link', { name: `Remove filter Label: ${top}` })).toBeVisible();

  // Add a domain on top: the label filter stays.
  await page.goto(page.url() + '&domain=go.dev');
  await expect(page.locator('#pages tbody tr')).toHaveCount(1);
  await expect(page.locator('#pages')).toContainText(`GoDoc ${s}`);

  // Remove the domain chip: back to the label only.
  await page.getByRole('link', { name: 'Remove filter Domain: go.dev' }).click();
  await expect(page.locator('#pages tbody tr')).toHaveCount(2);

  // Domains page lists go.dev.
  await page.goto('/domains');
  await expect(page.locator('#domains')).toContainText('go.dev');

  // Browse to the folder and open a page.
  await page.goto('/browse');
  await page.getByRole('link', { name: 'Toolbar', exact: true }).click();
  await page.getByRole('link', { name: top, exact: true }).click();
  await page.getByRole('link', { name: 'Go', exact: true }).click();
  await page.getByRole('link', { name: `GoDoc ${s}` }).click();
  await expect(page.getByRole('heading', { level: 1 })).toHaveText(`GoDoc ${s}`);
  await expect(page.getByText(`Labels: ${top} › Go`)).toBeVisible();
});
