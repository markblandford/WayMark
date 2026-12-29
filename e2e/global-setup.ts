import { execFileSync } from 'node:child_process';
import { join } from 'node:path';

// Builds the browser extension, including dist/chromium-e2e (pre-granted
// access to 127.0.0.1, because Playwright cannot click a permission prompt).
// Requires `npm ci` in /extension.
export default function globalSetup(): void {
  const dir = join(import.meta.dirname, '..', 'extension');
  execFileSync(process.execPath, ['build.mjs', '--e2e'], { cwd: dir, stdio: 'inherit' });
}
