import { test, expect } from '@playwright/test';
import { readFileSync } from 'node:fs';

// Download a version as a WayMark file, change the bookmarks, then restore
// from the file (docs/history.md, "Downloading and restoring from a file").
test('download a version, then restore it from the file', async ({ page, request }) => {
  await page.goto('/devices');
  await page.getByLabel('Name').fill(`History files ${Date.now()}`);
  await page.getByRole('button', { name: 'Create key' }).click();
  const key = (await page.locator('#new-key').textContent())!.trim();
  const auth = { Authorization: `Bearer ${key}` };
  const push = async (title: string) => {
    const cur = await (await request.get('/api/ext/tree', { headers: auth })).json();
    const roots = { toolbar: [{ type: 'bookmark', title, url: `https://${title.toLowerCase().replace(/\W/g, '')}.example/` }], menu: [], other: [], mobile: [] };
    const res = await request.put('/api/ext/tree', { headers: auth, data: { base: cur.version, baseTag: cur.tag, roots } });
    expect(res.status()).toBe(200);
    return (await res.json()).version as number;
  };

  const kept = await push('Keep me');
  await page.goto('/history');
  const downloading = page.waitForEvent('download');
  await page.getByRole('link', { name: `Download version ${kept}` }).click();
  const download = await downloading;
  expect(download.suggestedFilename()).toMatch(new RegExp(`^waymark-version-${kept}-\\d{4}-\\d{2}-\\d{2}\\.json$`));
  const path = await download.path();
  expect(JSON.parse(readFileSync(path, 'utf8'))).toMatchObject({ waymark: 1, kind: 'version', number: kept });

  await push('Replaced');
  await page.goto('/history');
  await page.getByLabel('WayMark file (.json)').setInputFiles(path);
  await page.getByRole('button', { name: 'Check file' }).click();
  await expect(page.getByRole('heading', { level: 2 })).toContainText(`Version ${kept} from`);
  await expect(page.locator('.card')).toContainText('1 bookmark in 0 folders');
  await page.getByRole('button', { name: 'Restore this file' }).click();

  await expect(page.getByRole('status').first()).toContainText(`Restored the file (version ${kept} from`);
  const cur = await (await request.get('/api/ext/tree', { headers: auth })).json();
  expect(cur.roots.toolbar[0].title).toBe('Keep me');
  expect(cur.current.from).toBe('a file');
  // No WayMark extension in this browser: no sync button.
  await expect(page.locator('#sync-browser')).toBeHidden();
});
