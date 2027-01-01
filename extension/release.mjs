// Release helpers for the extension (docs/development.md, "Releasing the
// extension"), used by .github/workflows/extension-release.yml and by hand:
//   node release.mjs check <tag>      the tag must be ext-v<manifest version>
//   node release.mjs package          zip dist/chromium (and an unsigned
//                                     dist/firefox, to look at) into artifacts/
//   node release.mjs updates          write artifacts/updates.json
// Run npm run build first.
import { execFileSync } from 'node:child_process';
import { mkdirSync, readFileSync, writeFileSync } from 'node:fs';
import { join } from 'node:path';
import { pathToFileURL } from 'node:url';

const root = import.meta.dirname;
export const ADDON_ID = 'waymark@blandford.dev';
const RELEASES = 'https://github.com/markblandford/WayMark/releases';

export const manifestVersion = () => JSON.parse(readFileSync(join(root, 'manifest.json'), 'utf8')).version;

/** An error message, or undefined when tag is ext-v<version>. */
export function checkTag(tag, version) {
  if (tag === `ext-v${version}`) return undefined;
  return `The tag ${tag || '(none)'} doesn't match the manifest version ${version}: tag ext-v${version}, or change "version" in extension/manifest.json.`;
}

/** Firefox's update manifest for a self-distributed add-on. */
export function updatesJson(version) {
  return JSON.stringify({
    addons: {
      [ADDON_ID]: {
        updates: [{ version, update_link: `${RELEASES}/download/ext-v${version}/waymark-firefox-${version}.xpi` }],
      },
    },
  }, null, 2) + '\n';
}

/** Zips the folder src (its contents at the top level) into outDir/name with web-ext. */
export async function packageDir(src, outDir, name) {
  mkdirSync(outDir, { recursive: true });
  execFileSync(join(root, 'node_modules', '.bin', 'web-ext'),
    ['build', '--source-dir', src, '--artifacts-dir', outDir, '--filename', name, '--overwrite-dest'],
    { stdio: ['ignore', 'ignore', 'inherit'], env: { ...process.env, NO_UPDATE_NOTIFIER: '1' } });
  return join(outDir, name);
}

async function main([cmd, arg]) {
  const version = manifestVersion();
  const artifacts = join(root, 'artifacts');
  switch (cmd) {
    case 'check': {
      const err = checkTag(arg, version);
      if (err) { console.error(err); process.exit(1); }
      console.log(`tag ${arg} matches version ${version}`);
      break;
    }
    case 'package':
      for (const [dir, name] of [['chromium', `waymark-chromium-${version}.zip`], ['firefox', `waymark-firefox-${version}-unsigned.zip`]]) {
        console.log(`wrote ${await packageDir(join(root, 'dist', dir), artifacts, name)}`);
      }
      break;
    case 'updates':
      mkdirSync(artifacts, { recursive: true });
      writeFileSync(join(artifacts, 'updates.json'), updatesJson(version));
      console.log(`wrote ${join(artifacts, 'updates.json')} for ${version}`);
      break;
    default:
      console.error('usage: node release.mjs check <tag> | package | updates');
      process.exit(2);
  }
}

if (process.argv[1] && import.meta.url === pathToFileURL(process.argv[1]).href) {
  await main(process.argv.slice(2));
}
