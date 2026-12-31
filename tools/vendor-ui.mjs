// Copies WayMark's UI assets from pinned packages into the repository:
//   internal/web/static/open-props.css  (Open Props tokens WayMark uses)
//   internal/web/static/icons.svg       (a sprite of the Lucide icons WayMark uses)
// Run from extension/ (where the packages are devDependencies):
//   cd extension && node ../tools/vendor-ui.mjs
// The output is committed; re-run only to update a package or add an icon.
import { readFileSync, writeFileSync } from 'node:fs';
import { join } from 'node:path';

const root = join(import.meta.dirname, '..');
const mods = join(root, 'extension', 'node_modules');
const out = join(root, 'internal', 'web', 'static');
const version = (pkg) => JSON.parse(readFileSync(join(mods, pkg, 'package.json'), 'utf8')).version;

// Open Props: only the token files WayMark uses (no normalize, no components).
const TOKENS = ['gray', 'cyan', 'orange', 'sizes', 'fonts', 'borders', 'shadows'];
const css = [
  `/* Open Props ${version('open-props')} tokens (${TOKENS.join(', ')}). MIT License, https://open-props.style */`,
  `/* Vendored by tools/vendor-ui.mjs; do not edit by hand. */`,
  ...TOKENS.map((t) => readFileSync(join(mods, 'open-props', `${t}.min.css`), 'utf8').trim()),
].join('\n');
writeFileSync(join(out, 'open-props.css'), css + '\n');

// Lucide: the icons WayMark uses, as <symbol>s that take the text colour.
export const ICONS = [
  'search', 'settings', 'bookmark', 'inbox', 'notebook-pen', 'tag', 'folder', 'globe', 'history',
  'monitor-smartphone', 'camera', 'archive', 'trash-2', 'refresh-cw', 'check', 'x', 'external-link',
  'eye-off', 'chevron-right', 'log-out',
];
const symbols = ICONS.map((name) => {
  const svg = readFileSync(join(mods, 'lucide-static', 'icons', `${name}.svg`), 'utf8');
  const inner = svg.slice(svg.indexOf('>', svg.indexOf('<svg')) + 1, svg.lastIndexOf('</svg>')).trim().replace(/\s*\n\s*/g, '');
  // The drawing attributes go on each symbol: a <use> clone inherits from
  // where it's used, not from this file's outer <svg>.
  return `  <symbol id="${name}" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round">${inner}</symbol>`;
});
const sprite = [
  `<!-- Lucide ${version('lucide-static')} icons used by WayMark. ISC License, https://lucide.dev -->`,
  `<!-- Vendored by tools/vendor-ui.mjs; do not edit by hand. -->`,
  `<svg xmlns="http://www.w3.org/2000/svg">`,
  ...symbols,
  `</svg>`,
].join('\n');
writeFileSync(join(out, 'icons.svg'), sprite + '\n');
console.log(`wrote open-props.css (${css.length} bytes) and icons.svg (${ICONS.length} icons)`);
