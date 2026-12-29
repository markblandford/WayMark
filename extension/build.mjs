// Builds the extension for each browser:
//   node build.mjs          -> dist/chromium, dist/firefox
//   node build.mjs --e2e    -> also dist/chromium-e2e (pre-granted access to 127.0.0.1 for Playwright)
// Steps: compile TypeScript with tsc into build/, then copy the compiled
// scripts, the static files and a per-browser manifest into each dist folder.
import { execFileSync } from 'node:child_process';
import { cpSync, mkdirSync, readFileSync, readdirSync, rmSync, writeFileSync } from 'node:fs';
import { join } from 'node:path';

const root = import.meta.dirname;
const e2e = process.argv.includes('--e2e');

rmSync(join(root, 'build'), { recursive: true, force: true });
execFileSync(join(root, 'node_modules', '.bin', 'tsc'), ['-p', root], { stdio: 'inherit' });

const base = JSON.parse(readFileSync(join(root, 'manifest.json'), 'utf8'));

const targets = {
  chromium: { ...base, background: { service_worker: 'background.js', type: 'module' } },
  firefox: {
    ...base,
    background: { scripts: ['background.js'], type: 'module' },
    browser_specific_settings: {
      gecko: {
        id: 'waymark@waymark.invalid', // placeholder until the add-on is signed
        strict_min_version: '142.0',
        data_collection_permissions: { required: ['bookmarksInfo'] },
      },
    },
  },
};
if (e2e) {
  targets['chromium-e2e'] = { ...targets.chromium, host_permissions: ['http://127.0.0.1/*'] };
}

const statics = readdirSync(join(root, 'src')).filter((f) => f.endsWith('.html') || f.endsWith('.css'));

for (const [name, manifest] of Object.entries(targets)) {
  const out = join(root, 'dist', name);
  rmSync(out, { recursive: true, force: true });
  mkdirSync(out, { recursive: true });
  cpSync(join(root, 'build'), out, { recursive: true });
  cpSync(join(root, 'icons'), join(out, 'icons'), { recursive: true });
  for (const f of statics) cpSync(join(root, 'src', f), join(out, f));
  writeFileSync(join(out, 'manifest.json'), JSON.stringify(manifest, null, 2) + '\n');
  console.log(`built dist/${name}`);
}
