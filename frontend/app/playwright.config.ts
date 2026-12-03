import { defineConfig } from '@playwright/test'

// End-to-end tests against the real API. scripts/e2e.sh starts the servers
// (the API, and `vite preview` on :4173 with /api proxied to it), so there
// is no webServer here.
export default defineConfig({
  // e2e/ and the adversarial specs (tests/adversarial/<feature>/*.spec.ts).
  testDir: '.',
  testMatch: ['e2e/*.spec.ts', 'tests/adversarial/**/*.spec.ts'],
  fullyParallel: false,
  retries: 0,
  reporter: [['list'], ['html', { open: 'never' }]],
  use: {
    baseURL: process.env.E2E_BASE_URL ?? 'http://localhost:4173',
    trace: 'retain-on-failure',
  },
  projects: [
    {
      name: 'celular',
      use: { browserName: 'chromium', viewport: { width: 390, height: 844 }, isMobile: true, hasTouch: true },
    },
    { name: 'tablet', use: { browserName: 'chromium', viewport: { width: 820, height: 1180 } } },
    { name: 'pc', use: { browserName: 'chromium', viewport: { width: 1440, height: 900 } } },
  ],
})
