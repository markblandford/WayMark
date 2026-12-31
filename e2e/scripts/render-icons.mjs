// Renders WayMark's mark (internal/web/static/waymark.svg) into PNG icons,
// using Playwright's Chromium (SVG rendering elsewhere is unreliable):
// - extension/icons/icon-{16,32,48,128}.png, the extension's toolbar icons;
// - internal/web/static/icon-{192,512}.png, the web app manifest's icons;
// - internal/web/static/icon-maskable-512.png, for Android to crop to its
//   icon shape: the mark inside the central 80% circle (the safe zone) on a
//   solid gray-0 square.
//   cd e2e && node scripts/render-icons.mjs
// The PNGs are committed; re-run only when the mark changes.
import { chromium } from '@playwright/test';
import { readFileSync } from 'node:fs';
import { join } from 'node:path';

const root = join(import.meta.dirname, '..', '..');
const svg = readFileSync(join(root, 'internal', 'web', 'static', 'waymark.svg'), 'utf8');
const sized = (n) => svg.replace('<svg ', `<svg width="${n}" height="${n}" `);

// The post with its outline is about 13.5 x 30.5 of the 32-unit view box, so
// its corners stay inside a circle of 80% of the square when the mark is
// drawn at 74% of the square's size.
const MASKABLE_SCALE = 0.74;
const BACKGROUND = '#f8f9fa'; // gray-0, the manifest's background_color

const outputs = [
  ...[16, 32, 48, 128].map((size) => ({ size, out: join(root, 'extension', 'icons', `icon-${size}.png`) })),
  ...[192, 512].map((size) => ({ size, out: join(root, 'internal', 'web', 'static', `icon-${size}.png`) })),
  { size: 512, maskable: true, out: join(root, 'internal', 'web', 'static', 'icon-maskable-512.png') },
];

const browser = await chromium.launch();
try {
  for (const { size, maskable, out } of outputs) {
    const page = await browser.newPage({ viewport: { width: size, height: size }, deviceScaleFactor: 1 });
    const body = maskable
      ? `<div id="icon" style="width:${size}px;height:${size}px;background:${BACKGROUND};display:grid;place-items:center">${sized(Math.round(size * MASKABLE_SCALE))}</div>`
      : `<div id="icon" style="width:${size}px;height:${size}px">${sized(size)}</div>`;
    await page.setContent(`<html><body style="margin:0;background:transparent">${body}</body></html>`);
    await page.locator('#icon').screenshot({ path: out, omitBackground: !maskable });
    await page.close();
    console.log(`wrote ${out}`);
  }
} finally {
  await browser.close();
}
