import { test, expect } from '@playwright/test';

test('ignore a site from a page view, then remove it', async ({ page, request }) => {
  const s = Date.now();
  const domain = `bank${s}.example`;

  await page.goto('/devices');
  await page.getByLabel('Name').fill(`Ignore ${s}`);
  await page.getByRole('button', { name: 'Create key' }).click();
  const key = (await page.locator('#new-key').textContent())!.trim();
  const auth = { Authorization: `Bearer ${key}` };
  const cur = await (await request.get('/api/ext/tree', { headers: auth })).json();
  cur.roots.toolbar.push(
    { type: 'bookmark', title: `Bank login ${s}`, url: `https://secure.${domain}/login` },
    { type: 'bookmark', title: `Bank home ${s}`, url: `https://www.${domain}/` },
  );
  expect((await request.put('/api/ext/tree', { headers: auth, data: { base: cur.version, roots: cur.roots } })).status()).toBe(200);

  // From the page view, ignore the whole domain: a confirmation comes first.
  await page.goto(`/pages?q=${s}`);
  await page.getByRole('link', { name: `Bank login ${s}` }).click();
  await page.getByRole('link', { name: `Ignore ${domain}` }).click();
  await expect(page.getByRole('heading', { level: 1 })).toHaveText(`Ignore ${domain}?`);
  await expect(page.getByText('It covers 2 of your pages.')).toBeVisible();
  await page.getByRole('button', { name: `Ignore ${domain}` }).click();

  // The list shows it with its count; the page shows the note, without Fetch again.
  await expect(page.getByRole('status')).toContainText(`Ignored ${domain}: 2 of your pages.`);
  await expect(page.locator('#ignored')).toContainText(domain);
  await page.goto(`/pages?q=${s}`);
  await page.getByRole('link', { name: `Bank login ${s}` }).click();
  await expect(page.getByText('Not fetched: on your ignore list')).toBeVisible();
  await expect(page.getByRole('button', { name: 'Fetch again' })).toHaveCount(0);

  // Remove it again.
  await page.getByRole('link', { name: 'Ignored sites' }).first().click();
  await page.getByRole('button', { name: `Remove ${domain}` }).click();
  await expect(page.getByRole('status')).toContainText(`${domain} is no longer ignored.`);
  await expect(page.locator('#ignored')).toHaveCount(0);
});
