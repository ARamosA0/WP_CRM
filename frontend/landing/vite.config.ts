import tailwindcss from '@tailwindcss/vite'
import react from '@vitejs/plugin-react'
import { defineConfig } from 'vitest/config'

// The landing is static HTML and CSS: the browser gets no JavaScript.
// `npm run build` makes it in three steps:
//   1. this client build only makes the CSS (and copies the fonts and
//      public/), with a manifest that says the CSS file's name;
//   2. an SSR build of src/render.tsx into dist-ssr/;
//   3. scripts/prerender.mjs writes one HTML file per page into dist/.
export default defineConfig({
  plugins: [react(), tailwindcss()],
  // Several pages, no SPA: an unknown path is a 404, not the home page.
  appType: 'mpa',
  build: {
    manifest: true,
    rollupOptions: { input: 'src/landing.css' },
  },
  test: {
    environment: 'jsdom',
    setupFiles: ['./src/test/setup.ts'],
    include: ['src/**/*.test.{ts,tsx}', 'scripts/**/*.test.{ts,mjs}'],
  },
})
