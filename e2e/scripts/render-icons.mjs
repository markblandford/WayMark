// Renders WayMark's mark into PNG icons, using Playwright's Chromium (SVG
// rendering elsewhere is unreliable). The mark has two drawings in
// internal/web/static/: waymark-small.svg for 16 and 32 px, where the full
// loop would blur, and waymark.svg (the full mark) for 48 px and up.
// - extension/icons/icon-{16,32}.png (small) and icon-{48,128}.png (full),
//   the extension's icons;
// - internal/web/static/icon-{192,512}.png (full), the web app manifest's icons;
// - internal/web/static/icon-maskable-512.png (full), for Android to crop to
//   its icon shape: the mark inside the central 80% circle (the safe zone) on
//   a solid gray-0 square.
//   cd e2e && node scripts/render-icons.mjs
// The PNGs are committed; re-run only when the mark changes.
import { chromium } from '@playwright/test';
import { readFileSync } from 'node:fs';
import { join } from 'node:path';

const root = join(import.meta.dirname, '..', '..');
const read = (f) => readFileSync(join(root, 'internal', 'web', 'static', f), 'utf8');
const drawings = { small: read('waymark-small.svg'), full: read('waymark.svg') };
const sized = (svg, n) => svg.replace('<svg ', `<svg width="${n}" height="${n}" `);

// The ribbon with its outline spans x 4.25-27.75 and y 0.75-30.75 of the
// 32-unit view box, so its farthest corner is this far from the centre.
const RIBBON_CORNER = Math.hypot(27.75 - 16, 16 - 0.75);
// The maskable icon draws the mark at this share of the square. Its corners
// must stay inside the safe circle (radius 40% of the square).
const MASKABLE_SCALE = 0.64;
if (RIBBON_CORNER * (MASKABLE_SCALE / 32) > 0.4) {
  throw new Error(`MASKABLE_SCALE ${MASKABLE_SCALE} puts the ribbon's corners outside Android's safe zone`);
}
const BACKGROUND = '#f8f9fa'; // gray-0, the manifest's background_color

const ext = (size) => join(root, 'extension', 'icons', `icon-${size}.png`);
const web = (name) => join(root, 'internal', 'web', 'static', name);
const outputs = [
  { size: 16, drawing: 'small', out: ext(16) },
  { size: 32, drawing: 'small', out: ext(32) },
  { size: 48, drawing: 'full', out: ext(48) },
  { size: 128, drawing: 'full', out: ext(128) },
  { size: 192, drawing: 'full', out: web('icon-192.png') },
  { size: 512, drawing: 'full', out: web('icon-512.png') },
  { size: 512, drawing: 'full', maskable: true, out: web('icon-maskable-512.png') },
];

const browser = await chromium.launch();
try {
  for (const { size, drawing, maskable, out } of outputs) {
    const svg = drawings[drawing];
    const page = await browser.newPage({ viewport: { width: size, height: size }, deviceScaleFactor: 1 });
    const body = maskable
      ? `<div id="icon" style="width:${size}px;height:${size}px;background:${BACKGROUND};display:grid;place-items:center">${sized(svg, Math.round(size * MASKABLE_SCALE))}</div>`
      : `<div id="icon" style="width:${size}px;height:${size}px">${sized(svg, size)}</div>`;
    await page.setContent(`<html><body style="margin:0;background:transparent">${body}</body></html>`);
    await page.locator('#icon').screenshot({ path: out, omitBackground: !maskable });
    await page.close();
    console.log(`wrote ${out} (${drawing})`);
  }
} finally {
  await browser.close();
}
