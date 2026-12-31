import { test, expect, type Page } from '@playwright/test';

/** Relative luminance of a computed "rgb(r, g, b)" colour (WCAG formula). */
async function bgLuminance(page: Page): Promise<number> {
  const rgb = await page.evaluate(() => getComputedStyle(document.body).backgroundColor);
  const [r, g, b] = rgb.match(/\d+/g)!.map(Number).map((v) => {
    const c = v / 255;
    return c <= 0.04045 ? c / 12.92 : ((c + 0.055) / 1.055) ** 2.4;
  });
  return 0.2126 * r! + 0.7152 * g! + 0.0722 * b!;
}

test('light and dark follow the system setting', async ({ page }) => {
  await page.emulateMedia({ colorScheme: 'light' });
  await page.goto('/pages');
  expect(await bgLuminance(page)).toBeGreaterThan(0.8);
  await page.emulateMedia({ colorScheme: 'dark' });
  await page.goto('/pages');
  expect(await bgLuminance(page)).toBeLessThan(0.05);
});

test('keyboard focus is visible, styles and icons come from WayMark, no policy errors', async ({ page, baseURL }) => {
  const foreign: string[] = [];
  const policy: string[] = [];
  page.on('request', (r) => { if (!r.url().startsWith(baseURL!) && !r.url().startsWith('data:')) foreign.push(r.url()); });
  page.on('console', (m) => { if (/Content Security Policy|Refused to/.test(m.text())) policy.push(m.text()); });
  for (const path of ['/pages', '/removed', '/history', '/devices', '/browse', '/domains', '/ignored', '/add']) {
    await page.goto(path);
    await expect(page.locator('link[href="/static/waymark.css"]')).toHaveCount(1);
  }
  // Stylesheets and the sprite actually loaded and apply.
  await page.goto('/pages');
  const navIcon = page.locator('nav.site svg.icon').first();
  await expect(navIcon).toBeVisible();
  expect(await navIcon.evaluate((e) => e.getBoundingClientRect().width)).toBeGreaterThan(10);
  // Tab to a nav link: the focus ring shows.
  await page.locator('body').press('Tab');
  await page.keyboard.press('Tab');
  const outline = await page.evaluate(() => {
    const s = getComputedStyle(document.activeElement!);
    return { style: s.outlineStyle, width: parseFloat(s.outlineWidth) };
  });
  expect(outline.style).not.toBe('none');
  expect(outline.width).toBeGreaterThanOrEqual(2);
  expect(foreign, 'requests to other sites').toEqual([]);
  expect(policy, 'security policy errors').toEqual([]);
});
