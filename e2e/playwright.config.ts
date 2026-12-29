import { defineConfig, devices } from '@playwright/test';
import { mkdtempSync } from 'node:fs';
import { tmpdir } from 'node:os';
import { join } from 'node:path';

// Each run gets a fresh database, so tests never depend on leftover state.
const dbPath = join(mkdtempSync(join(tmpdir(), 'waymark-e2e-')), 'waymark.db');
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
  projects: [
    { name: 'chromium', use: { ...devices['Desktop Chrome'] }, testIgnore: /extension\.spec\.ts/ },
    // The dev server has one shared test user, so the extension journeys run
    // after the other tests rather than racing their pushes.
    { name: 'extension', testMatch: /extension\.spec\.ts/, dependencies: ['chromium'] },
  ],
  // Build and start a dev build (fixed test user, no Cloudflare Access) on loopback.
  webServer: {
    command: 'go build -tags dev -o .bin/waymark-dev ../cmd/waymark && .bin/waymark-dev serve',
    env: { WAYMARK_DB: dbPath, WAYMARK_LISTEN: `127.0.0.1:${port}` },
    url: `http://127.0.0.1:${port}/`,
    reuseExistingServer: false,
    timeout: 120_000,
  },
});
