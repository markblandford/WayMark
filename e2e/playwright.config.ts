import { defineConfig, devices } from '@playwright/test';
import { mkdtempSync } from 'node:fs';
import { tmpdir } from 'node:os';
import { join } from 'node:path';

// Each run gets a fresh database, so tests never depend on leftover state.
const dbPath = join(mkdtempSync(join(tmpdir(), 'waymark-e2e-')), 'waymark.db');
const port = 18090;

export default defineConfig({
  testDir: './tests',
  fullyParallel: true,
  forbidOnly: !!process.env.CI,
  reporter: 'list',
  use: {
    baseURL: `http://127.0.0.1:${port}`,
    trace: 'retain-on-failure',
  },
  projects: [{ name: 'chromium', use: { ...devices['Desktop Chrome'] } }],
  // Build and start a dev build (fixed test user, no Cloudflare Access) on loopback.
  webServer: {
    command: 'go build -tags dev -o .bin/waymark-dev ../cmd/waymark && .bin/waymark-dev serve',
    env: { WAYMARK_DB: dbPath, WAYMARK_LISTEN: `127.0.0.1:${port}` },
    url: `http://127.0.0.1:${port}/`,
    reuseExistingServer: false,
    timeout: 120_000,
  },
});
