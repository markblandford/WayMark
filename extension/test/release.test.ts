import { test } from 'node:test';
import assert from 'node:assert/strict';
import { mkdtempSync, mkdirSync, readFileSync, writeFileSync } from 'node:fs';
import { tmpdir } from 'node:os';
import { join } from 'node:path';
// @ts-ignore: a plain .mjs module
import { checkTag, updatesJson, packageDir, ADDON_ID } from '../release.mjs';

test('the tag must be ext-v plus the manifest version', () => {
  assert.equal(checkTag('ext-v0.1.0', '0.1.0'), undefined);
  for (const tag of ['ext-v0.1.1', 'v0.1.0', 'ext-v0.1', 'ext-v0.1.0-beta', '']) {
    const err = checkTag(tag, '0.1.0');
    assert.match(err ?? '', /doesn't match the manifest version 0\.1\.0/, tag);
    assert.ok(err?.includes(tag || '(none)'), tag);
  }
});

test('updates.json lists the version and its download', () => {
  assert.equal(ADDON_ID, 'waymark@blandford.dev');
  assert.deepEqual(JSON.parse(updatesJson('0.2.0')), {
    addons: {
      'waymark@blandford.dev': {
        updates: [{
          version: '0.2.0',
          update_link: 'https://github.com/markblandford/WayMark/releases/download/ext-v0.2.0/waymark-firefox-0.2.0.xpi',
        }],
      },
    },
  });
});

/** The names of the files in a zip, from its central directory. */
function zipNames(buf: Buffer): string[] {
  const names: string[] = [];
  const sig = Buffer.from([0x50, 0x4b, 0x01, 0x02]);
  for (let i = buf.indexOf(sig); i >= 0; i = buf.indexOf(sig, i + 46)) {
    const n = buf.readUInt16LE(i + 28);
    names.push(buf.subarray(i + 46, i + 46 + n).toString('utf8'));
  }
  return names;
}

test('a package is a zip with manifest.json at its top level', async () => {
  const dir = mkdtempSync(join(tmpdir(), 'wm-pkg-'));
  const src = join(dir, 'src');
  mkdirSync(join(src, 'icons'), { recursive: true });
  writeFileSync(join(src, 'manifest.json'), JSON.stringify({ manifest_version: 3, name: 'WayMark', version: '0.1.0' }));
  writeFileSync(join(src, 'popup.js'), '// x');
  writeFileSync(join(src, 'icons', 'icon-16.png'), 'png');
  const out = await packageDir(src, join(dir, 'out'), 'waymark-chromium-0.1.0.zip');
  const names = zipNames(readFileSync(out));
  assert.ok(names.includes('manifest.json'), names.join(', '));
  assert.ok(names.includes('icons/icon-16.png'), names.join(', '));
  assert.ok(names.every((n) => !n.startsWith('src/')), 'no enclosing folder');
});

test('the release workflow signs and publishes only after every check', () => {
  const yml = readFileSync(join(import.meta.dirname, '..', '..', '.github', 'workflows', 'extension-release.yml'), 'utf8');
  const at = (s: string) => {
    const i = yml.indexOf(s);
    assert.ok(i >= 0, `workflow has ${s}`);
    return i;
  };
  const sign = at('web-ext sign');
  for (const step of ['release.mjs check "$GITHUB_REF_NAME"', 'npm run typecheck', 'npm test', 'npm run build', 'npm run lint:firefox']) {
    assert.ok(at(step) < sign, `${step} runs before signing`);
  }
  assert.ok(at('gh release create') > sign, 'publishing comes last');
  assert.ok(at('--channel unlisted') > 0);
  assert.match(yml, /tags: \['ext-v\*'\]/);
  // Actions pinned to full commits.
  for (const m of yml.matchAll(/uses: ([^\s]+)/g)) assert.match(m[1]!, /@[0-9a-f]{40}$/, m[1]);
});
