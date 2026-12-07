// @vitest-environment node
// Adversarial (story 3): the real build (vite + scripts/prerender.mjs) with
// odd values of LANDING_APP_URL and LANDING_PUBLICAR. The build is made once
// into frontend/node_modules/.cache/ (ignored by git) and each case runs the
// prerender on a fresh copy; nothing is written into frontend/landing/.
import { execFileSync, spawnSync } from 'node:child_process'
import { cpSync, existsSync, mkdirSync, readdirSync, readFileSync, rmSync } from 'node:fs'
import { join, resolve } from 'node:path'
import { afterAll, beforeAll, describe, expect, test } from 'vitest'

const landing = resolve(import.meta.dirname, '../..')
const tmp = resolve(landing, `../node_modules/.cache/landing-adv-${process.pid}`)
const limpio = join(tmp, 'limpio')
let caso = 0

beforeAll(() => {
  mkdirSync(join(limpio, 'scripts'), { recursive: true })
  const vite = (...args: string[]) =>
    execFileSync(process.execPath, [resolve(landing, '../node_modules/vite/bin/vite.js'), 'build', ...args], {
      cwd: landing,
      stdio: 'pipe',
    })
  vite('--outDir', join(limpio, 'dist'), '--emptyOutDir')
  vite('--ssr', 'src/render.tsx', '--outDir', join(limpio, 'dist-ssr'), '--emptyOutDir')
  cpSync(join(landing, 'scripts/prerender.mjs'), join(limpio, 'scripts/prerender.mjs'))
}, 180_000)

afterAll(() => rmSync(tmp, { recursive: true, force: true }))

// prerender runs scripts/prerender.mjs on a fresh copy of the build.
function prerender(env: Record<string, string | undefined>) {
  caso += 1
  const dir = join(tmp, `caso-${caso}`)
  cpSync(limpio, dir, { recursive: true })
  const r = spawnSync(process.execPath, ['scripts/prerender.mjs'], {
    cwd: dir,
    env: { PATH: process.env.PATH, ...env },
    encoding: 'utf8',
  })
  const leer = (f: string) => (existsSync(join(dir, 'dist', f)) ? readFileSync(join(dir, 'dist', f), 'utf8') : '')
  return { code: r.status, out: `${r.stdout}${r.stderr}`, dir, leer }
}

const hrefs = (html: string) => [...html.matchAll(/<a [^>]*href="([^"]*)"/g)].map((m) => m[1]!.replaceAll('&amp;', '&'))

describe('LANDING_APP_URL', () => {
  test.each([
    ['vacía', ''],
    ['javascript:', 'javascript:alert(document.cookie)'],
    ['JavaScript: con espacios', '  JavaScript:alert(1)'],
    ['data:', 'data:text/html,<script>alert(1)</script>'],
    ['ftp:', 'ftp://ejemplo.pe'],
    ['sin esquema', 'app.ejemplo.pe'],
    ['relativa', '/registro'],
  ])('%s: el build falla y lo dice', (_n, url) => {
    const r = prerender({ LANDING_APP_URL: url })
    expect(r.code, r.out).not.toBe(0)
    expect(r.out).toMatch(/LANDING_APP_URL/)
  })

  test('no definida: el build falla', () => {
    const r = prerender({})
    expect(r.code, r.out).not.toBe(0)
  })

  test('con comillas: no abre atributos nuevos en el HTML', () => {
    const r = prerender({ LANDING_APP_URL: 'https://app.ejemplo.pe/"onmouseover="alert(1)' })
    if (r.code !== 0) return
    const html = r.leer('index.html')
    expect(html).not.toMatch(/\sonmouseover=/i)
  })

  test.each([
    ['?query', 'https://app.ejemplo.pe/?utm_source=landing'],
    ['#hash', 'https://app.ejemplo.pe/#x'],
  ])('con %s: o falla el build o "Crear cuenta gratis" lleva a /registro', (_n, url) => {
    const r = prerender({ LANDING_APP_URL: url })
    if (r.code !== 0) return
    const registro = hrefs(r.leer('index.html')).filter((h) => h.includes('registro'))
    expect(registro.length).toBeGreaterThan(0)
    for (const h of registro) {
      expect(new URL(h).pathname, h).toBe('/registro')
    }
  })

  test('http:// en mayúsculas y con ruta: funciona', () => {
    const r = prerender({ LANDING_APP_URL: 'HTTPS://App.Ejemplo.pe/nimbra/' })
    expect(r.code, r.out).toBe(0)
    for (const h of hrefs(r.leer('index.html')).filter((x) => x.includes('registro'))) {
      expect(new URL(h).href).toBe('https://app.ejemplo.pe/nimbra/registro')
    }
  })
})

describe('LANDING_PUBLICAR', () => {
  test('=1 con las páginas legales provisionales: el build falla y nombra los marcadores', () => {
    const r = prerender({ LANDING_APP_URL: 'https://app.ejemplo.pe', LANDING_PUBLICAR: '1' })
    expect(r.code, r.out).not.toBe(0)
    expect(r.out).toMatch(/\[RUC\]/)
  })

  test.each(['true', 'si', ' 1', 'yes'])('=%j (quien quiso publicar) tampoco publica con marcadores', (v) => {
    const r = prerender({ LANDING_APP_URL: 'https://app.ejemplo.pe', LANDING_PUBLICAR: v })
    expect(r.code, `LANDING_PUBLICAR=${JSON.stringify(v)} publicó con [RUC]…:\n${r.out}`).not.toBe(0)
  })

  test('sin LANDING_PUBLICAR: construye, avisa y dist/ no tiene JavaScript ni restos del build', () => {
    const r = prerender({ LANDING_APP_URL: 'https://app.ejemplo.pe' })
    expect(r.code, r.out).toBe(0)
    expect(r.out).toMatch(/no publicar/)
    const files = readdirSync(join(r.dir, 'dist'), { recursive: true }).map(String)
    expect(files.filter((f) => /\.(m?js|map)$/.test(f))).toEqual([])
    expect(files.filter((f) => f.startsWith('.vite'))).toEqual([])
    expect(files).toEqual(expect.arrayContaining(['index.html', 'privacidad.html', 'terminos.html', 'eliminacion-de-datos.html']))
  })
})
