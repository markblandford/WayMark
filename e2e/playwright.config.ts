import { defineConfig, devices } from '@playwright/test';
import { mkdirSync, rmSync } from 'node:fs';
import { join } from 'node:path';

// The test database lives in e2e/.data (git-ignored). This file is loaded by
// the main process and again by each worker; only the main process (no
// TEST_WORKER_INDEX) empties the folder, so every run starts from a fresh
// database. global-teardown.ts removes the folder when the run ends.
export const dataDir = join(import.meta.dirname, '.data');
if (process.env.TEST_WORKER_INDEX === undefined) {
  rmSync(dataDir, { recursive: true, force: true });
  mkdirSync(dataDir, { recursive: true });
}
const dbPath = join(dataDir, 'waymark.db');
const port = 18090;

export default defineConfig({
  testDir: './tests',
  // All journeys share the dev server's single test user, so they run one at
  // a time: in parallel, one test's push or Inbox save shifts another's versions.
  fullyParallel: false,
  workers: 1,
  forbidOnly: !!process.env.CI,
  reporter: 'list',
  use: {
    baseURL: `http://127.0.0.1:${port}`,
    trace: 'retain-on-failure',
  },
  // Builds the extension (including the e2e variant) before any test runs.
  globalSetup: './global-setup.ts',
  globalTeardown: './global-teardown.ts',
  projects: [
    { name: 'chromium', use: { ...devices['Desktop Chrome'] }, testIgnore: /extension.*\.spec\.ts/ },
    // The dev server has one shared test user, so the extension journeys run
    // after the other tests rather than racing their pushes.
    { name: 'extension', testMatch: /extension.*\.spec\.ts/, dependencies: ['chromium'] },
  ],
  // Build and start a dev build (fixed test user, no Cloudflare Access) on loopback.
  webServer: {
    command: 'go build -tags dev -o .bin/waymark-dev ../cmd/waymark && .bin/waymark-dev serve',
    // WAYMARK_FETCH=off: the tests never make outbound requests to the sites they bookmark.
    env: { WAYMARK_DB: dbPath, WAYMARK_LISTEN: `127.0.0.1:${port}`, WAYMARK_FETCH: 'off' },
    url: `http://127.0.0.1:${port}/`,
    reuseExistingServer: false,
    timeout: 120_000,
  },
});
