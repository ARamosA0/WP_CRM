// Last step of `npm run build`: writes one HTML file per page into dist/
// (dist/index.html, dist/privacidad.html…) with the SSR build of
// src/render.tsx and the CSS of the client build.
//
//   LANDING_APP_URL   where the app runs, for "Crear cuenta gratis" (required)
//   LANDING_PUBLICAR  set (other than 0, false or no) when the build is going
//                     to be published: then it fails while a page is still
//                     provisional or has missing data ("[RUC]"…)
import { readdir, readFile, rm, writeFile } from 'node:fs/promises'
import { join } from 'node:path'

const fail = (msg) => {
  console.error(`landing: ${msg}`)
  process.exit(1)
}

const appUrl = process.env.LANDING_APP_URL
if (!appUrl) fail('falta LANDING_APP_URL (por ejemplo http://localhost:8088)')
try {
  const url = new URL(appUrl)
  if (!/^https?:$/.test(url.protocol)) throw new Error()
  if (url.search || url.hash) fail(`LANDING_APP_URL no lleva ? ni #: ${appUrl}`)
} catch {
  fail(`LANDING_APP_URL no es una URL http(s): ${appUrl}`)
}
const publish = !['', '0', 'false', 'no'].includes((process.env.LANDING_PUBLICAR ?? '').trim().toLowerCase())

const manifest = JSON.parse(await readFile('dist/.vite/manifest.json', 'utf8'))
const css = manifest['src/landing.css']?.file
if (!css) fail('el build no produjo src/landing.css')

const { PAGES, renderPage, findPlaceholders } = await import('../dist-ssr/render.js')
const missing = []
for (const page of PAGES) {
  const html = await renderPage(page.path, { appUrl, cssHref: `/${css}` })
  for (const p of findPlaceholders(html)) missing.push(`${page.path}: ${p}`)
  // /privacidad → dist/privacidad.html: a static host (nginx with
  // try_files $uri.html, GitHub Pages, vite preview) serves it at the path
  // without a trailing slash, the one the links use.
  await writeFile(page.path === '/' ? 'dist/index.html' : join('dist', `${page.path.slice(1)}.html`), html)
}
await rm('dist/.vite', { recursive: true, force: true })

// The browser gets no JavaScript: a .js in dist/ is a mistake.
const files = await readdir('dist', { recursive: true })
const scripts = files.filter((f) => f.endsWith('.js'))
if (scripts.length) fail(`dist/ tiene JavaScript: ${scripts.join(', ')}`)

if (missing.length) {
  const list = missing.join('\n  ')
  if (publish) fail(`faltan datos, no se puede publicar:\n  ${list}`)
  console.warn(`landing: datos pendientes (no publicar así):\n  ${list}`)
}
console.log(`landing: ${PAGES.length} páginas en dist/`)
