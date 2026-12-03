import tailwindcss from '@tailwindcss/vite'
import react from '@vitejs/plugin-react'
import { VitePWA } from 'vite-plugin-pwa'
import { defineConfig } from 'vitest/config'
import { manifest } from './pwa-manifest.ts'

// The API runs apart (cmd/api on :8080). In development and in `vite
// preview` (used by the e2e tests) the browser talks only to this origin,
// and /api is proxied, so the session cookie stays first-party.
const api = { '/api': { target: 'http://localhost:8080', changeOrigin: false } }

export default defineConfig({
  plugins: [
    react(),
    tailwindcss(),
    VitePWA({
      registerType: 'autoUpdate',
      includeAssets: ['icon.svg'],
      manifest,
      workbox: {
        // The fonts too: the identity promises the type works offline.
        globPatterns: ['**/*.{js,css,html,svg,png,woff2}'],
        // The API must never be answered from the cache.
        navigateFallbackDenylist: [/^\/api\//],
      },
    }),
  ],
  server: { proxy: api },
  preview: { proxy: api },
  test: {
    // One worker per core makes the jsdom files compete for the CPU, and a
    // logout-then-navigate flow (MasLogout.test.tsx) sometimes did not
    // settle; with 4 workers it is stable and the suite is just as fast.
    maxWorkers: 4,
    environment: 'jsdom',
    setupFiles: ['./src/test/setup.ts'],
    include: ['src/**/*.test.{ts,tsx}', 'tests/**/*.test.{ts,tsx}'],
  },
})
