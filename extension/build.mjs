// Builds the extension for each browser:
//   node build.mjs          -> dist/chromium, dist/firefox
//   node build.mjs --e2e    -> also dist/chromium-e2e (pre-granted access to 127.0.0.1 for Playwright)
// Steps: compile TypeScript with tsc into build/, then copy the compiled
// scripts, the static files and a per-browser manifest into each dist folder.
import { execFileSync } from 'node:child_process';
import { cpSync, mkdirSync, readFileSync, readdirSync, rmSync, writeFileSync } from 'node:fs';
import { join } from 'node:path';
import { manifests } from './manifests.mjs';

const root = import.meta.dirname;
const e2e = process.argv.includes('--e2e');

rmSync(join(root, 'build'), { recursive: true, force: true });
execFileSync(join(root, 'node_modules', '.bin', 'tsc'), ['-p', root], { stdio: 'inherit' });

const base = JSON.parse(readFileSync(join(root, 'manifest.json'), 'utf8'));

const targets = manifests(base, { e2e });

const statics = readdirSync(join(root, 'src')).filter((f) => f.endsWith('.html') || f.endsWith('.css'));

for (const [name, manifest] of Object.entries(targets)) {
  const out = join(root, 'dist', name);
  rmSync(out, { recursive: true, force: true });
  mkdirSync(out, { recursive: true });
  cpSync(join(root, 'build'), out, { recursive: true });
  cpSync(join(root, 'icons'), join(out, 'icons'), { recursive: true });
  for (const f of statics) cpSync(join(root, 'src', f), join(out, f));
  // WayMark's shared look (tokens, styles, icon sprite and mark), from the
  // server's static files: one source for the web app and the extension.
  const shared = join(root, '..', 'internal', 'web', 'static');
  for (const f of ['open-props.css', 'waymark.css', 'icons.svg']) cpSync(join(shared, f), join(out, f));
  for (const f of ['waymark.svg', 'waymark-small.svg']) cpSync(join(shared, f), join(out, 'icons', f));
  // Mozilla's Readability (Apache-2.0), injected into pages as a file to find
  // their main text. Copied from node_modules, so it follows package.json.
  mkdirSync(join(out, 'vendor'), { recursive: true });
  cpSync(join(root, 'node_modules', '@mozilla', 'readability', 'Readability.js'), join(out, 'vendor', 'Readability.js'));
  cpSync(join(root, 'node_modules', '@mozilla', 'readability', 'LICENSE.md'), join(out, 'vendor', 'Readability.LICENSE.md'));
  writeFileSync(join(out, 'manifest.json'), JSON.stringify(manifest, null, 2) + '\n');
  console.log(`built dist/${name}`);
}
