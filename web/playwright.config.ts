import { defineConfig } from '@playwright/test';

export default defineConfig({
  testDir: 'e2e',
  timeout: 30_000,
  outputDir: 'test-results',
  use: { channel: 'chrome', viewport: { width: 1280, height: 800 }, actionTimeout: 8_000 },
});
