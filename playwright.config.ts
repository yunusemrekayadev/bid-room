import { existsSync } from 'node:fs'
import { defineConfig, devices } from '@playwright/test'

if (existsSync('.env')) process.loadEnvFile('.env')

export default defineConfig({
  testDir: './e2e',
  workers: 1,
  timeout: 35_000,
  expect: { timeout: 10_000 },
  reporter: 'list',
  outputDir: 'test-results/browser',
  use: {
    ...devices['Desktop Chrome'],
    baseURL: process.env.BID_ROOM_BASE_URL ?? 'http://127.0.0.1:4225',
    screenshot: 'only-on-failure',
    trace: 'off',
    reducedMotion: 'reduce',
  },
})
