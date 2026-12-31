import { test, expect, type Page } from '@playwright/test';

// Android's share sheet opens /add?title=…&text=…&url=… in the installed
// app (manifest.webmanifest's share_target). Many apps put the address in
// the text. This drives that request at a phone's size.
test.use({ viewport: { width: 360, height: 740 }, hasTouch: true, isMobile: true });

async function fitsPhone(page: Page) {
  const { scroll, client } = await page.evaluate(() => ({
    scroll: document.documentElement.scrollWidth, client: document.documentElement.clientWidth,
  }));
  expect(scroll, 'no sideways scrolling').toBeLessThanOrEqual(client);
}

test('share a page from another app, then save it with one tap', async ({ page }) => {
  const url = `https://share-e2e-${Date.now()}.example/article`;
  const share = `/add?${new URLSearchParams({ text: `Great read — ${url}.` })}`;

  await page.goto(share);
  await expect(page.getByLabel('URL')).toHaveValue(url);
  await expect(page.getByLabel('Title (optional)')).toHaveValue('Great read');
  await fitsPhone(page);
  const body = await page.locator('main').boundingBox();
  for (const field of [page.getByLabel('URL'), page.getByLabel('Title (optional)')]) {
    const box = (await field.boundingBox())!;
    expect(box.width, 'fields span the width').toBeGreaterThan(body!.width * 0.9);
  }
  const save = page.getByRole('button', { name: 'Save to Inbox' });
  expect((await save.boundingBox())!.height, 'big enough to tap').toBeGreaterThanOrEqual(44);

  await save.tap();
  await expect(page.getByRole('status').first()).toContainText('Saved to your Inbox as version');
  await fitsPhone(page);

  // Shared again: nothing new.
  await page.goto(share);
  await page.getByRole('button', { name: 'Save to Inbox' }).tap();
  await expect(page.getByRole('status').first()).toContainText('already in your Inbox');
  await fitsPhone(page);
});
