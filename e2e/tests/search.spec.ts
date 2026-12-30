import { test, expect } from '@playwright/test';

test('search from the nav, combine with a label, open a result', async ({ page, request }) => {
  const s = Date.now();
  const top = `Search E2E ${s}`;

  await page.goto('/devices');
  await page.getByLabel('Name').fill(`Search ${s}`);
  await page.getByRole('button', { name: 'Create key' }).click();
  const key = (await page.locator('#new-key').textContent())!.trim();
  const auth = { Authorization: `Bearer ${key}` };
  const cur = await (await request.get('/api/ext/tree', { headers: auth })).json();
  cur.roots.toolbar.push(
    { type: 'folder', title: top, children: [
      { type: 'bookmark', title: `Kubernetes networking ${s}`, url: `https://k8s.example/net-${s}` },
    ] },
    { type: 'bookmark', title: `Kubernetes storage ${s}`, url: `https://k8s.example/storage-${s}` },
  );
  expect((await request.put('/api/ext/tree', { headers: auth, data: { base: cur.version, roots: cur.roots } })).status()).toBe(200);

  // "/" focuses the nav search box from any page, without typing the slash.
  await page.goto('/history');
  await page.locator('body').press('/');
  const box = page.getByRole('searchbox', { name: 'Search pages' });
  await expect(box).toBeFocused();
  await expect(box).toHaveValue('');

  // Search: both pages match, with the matching word highlighted.
  await box.fill(`kube ${s}`);
  await box.press('Enter');
  await expect(page).toHaveURL(/\/pages\?q=/);
  await expect(page.locator('#pages tbody tr')).toHaveCount(2);
  await expect(page.locator('#pages mark').first()).toHaveText('Kubernetes');
  await expect(box).toHaveValue(`kube ${s}`);

  // Add a label from the sidebar: the search stays.
  await page.locator('#sidebar').getByRole('link', { name: top, exact: true }).click();
  await expect(page.locator('#pages tbody tr')).toHaveCount(1);
  await expect(page.getByRole('link', { name: `Remove filter Label: ${top}` })).toBeVisible();

  // Remove the search chip: the label filter stays.
  await page.getByRole('link', { name: /^Remove filter Search:/ }).click();
  await expect(page.getByRole('link', { name: /^Remove filter Search:/ })).toHaveCount(0);
  await expect(page.getByRole('link', { name: `Remove filter Label: ${top}` })).toBeVisible();
  await expect(page.locator('#pages tbody tr')).toHaveCount(1);

  // Open the result.
  await page.getByRole('link', { name: `Kubernetes networking ${s}` }).click();
  await expect(page.getByRole('heading', { level: 1 })).toHaveText(`Kubernetes networking ${s}`);
});
