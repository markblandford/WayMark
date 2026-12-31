// Renders WayMark's mark (internal/web/static/waymark.svg) into the
// extension's toolbar icons, extension/icons/icon-{16,32,48,128}.png, using
// Playwright's Chromium (SVG rendering elsewhere is unreliable).
//   cd e2e && node scripts/render-icons.mjs
// The PNGs are committed; re-run only when the mark changes.
import { chromium } from '@playwright/test';
import { readFileSync } from 'node:fs';
import { join } from 'node:path';

const root = join(import.meta.dirname, '..', '..');
const svg = readFileSync(join(root, 'internal', 'web', 'static', 'waymark.svg'), 'utf8');
const browser = await chromium.launch();
try {
  for (const size of [16, 32, 48, 128]) {
    const page = await browser.newPage({ viewport: { width: size, height: size }, deviceScaleFactor: 1 });
    await page.setContent(`<html><body style="margin:0;background:transparent">${svg.replace('<svg ', `<svg width="${size}" height="${size}" `)}</body></html>`);
    const out = join(root, 'extension', 'icons', `icon-${size}.png`);
    await page.locator('svg').screenshot({ path: out, omitBackground: true });
    await page.close();
    console.log(`wrote ${out}`);
  }
} finally {
  await browser.close();
}
