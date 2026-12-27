import { defineConfig, devices } from '@playwright/test'

const chrome = process.env.CHROME ? { launchOptions: { executablePath: process.env.CHROME, args: ['--no-sandbox'] } } : { channel: 'chrome' }

export default defineConfig({
  testDir: 'tests',
  timeout: 45_000,
  expect: { timeout: 8_000 },
  fullyParallel: true,
  forbidOnly: !!process.env.CI,
  retries: 0,
  workers: process.env.CI ? 2 : undefined,
  reporter: process.env.CI ? [['github'], ['list']] : [['list']],
  use: { locale: 'en-IN', timezoneId: 'Asia/Kolkata', trace: 'retain-on-failure', ...chrome },
  projects: [
    { name: 'desktop', use: { viewport: { width: 1366, height: 800 } } },
    { name: 'phone', use: { ...devices['Pixel 7'], ...chrome }, testMatch: /(account|book|access|safety)\.spec\.js/ },
  ],
})
