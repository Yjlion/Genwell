import { defineConfig } from '@playwright/test'

export default defineConfig({
  testDir: 'e2e',
  fullyParallel: true,
  workers: 3,
  timeout: 40_000,
  expect: { timeout: 8_000 },
  use: {
    actionTimeout: 8_000,
    viewport: { width: 1360, height: 860 },
    launchOptions: { executablePath: process.env.CHROMIUM || undefined },
  },
})
