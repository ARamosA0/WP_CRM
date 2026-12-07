// Adversarial (story 3): the HTML of every page, as a search engine or
// Meta's review gets it. Nothing may run JavaScript, every page is complete
// on its own, and LANDING_APP_URL cannot turn a link into something else.
import { readFileSync } from 'node:fs'
import { resolve } from 'node:path'
import { describe, expect, test } from 'vitest'
import { findPlaceholders, PAGES } from '../render'
import { WHATSAPP_URL } from '../site'
import { APP_URL, render, texto } from './helpers'

const RUTAS = PAGES.map((p) => p.path)

describe.each(RUTAS)('%s', (path) => {
  test('nada ejecuta JavaScript: ni <script>, ni on*, ni javascript:/data:/vbscript: en enlaces o recursos', async () => {
    const { html, doc } = await render(path)
    expect(html).not.toMatch(/<script/i)
    expect(html).not.toMatch(/<(iframe|object|embed|form|base)\b/i)
    for (const el of doc.querySelectorAll('*')) {
      for (const a of el.attributes) {
        expect(a.name, `${el.tagName} ${a.name}`).not.toMatch(/^on/i)
        if (['href', 'src', 'action', 'formaction', 'xlink:href', 'srcset'].includes(a.name)) {
          expect(a.value.trim(), `${el.tagName} ${a.name}`).not.toMatch(/^(javascript|data|vbscript):/i)
        }
      }
    }
    // Inline styles would be blocked by the CSP of nginx.conf (style-src 'self').
    expect(doc.querySelectorAll('[style], style')).toHaveLength(0)
  })

  test('SEO mínimo: lang es-PE, un title propio de ≤ 60 caracteres, description de 50 a 160', async () => {
    const { doc } = await render(path)
    expect(doc.documentElement.lang).toBe('es-PE')
    const title = doc.title
    expect(title.length, title).toBeGreaterThan(10)
    expect(title.length, title).toBeLessThanOrEqual(60)
    const desc = doc.querySelector('meta[name="description"]')?.getAttribute('content') ?? ''
    expect(desc.length, desc).toBeGreaterThanOrEqual(50)
    expect(desc.length, desc).toBeLessThanOrEqual(160)
    expect(doc.querySelectorAll('title')).toHaveLength(1)
    expect(doc.querySelectorAll('meta[name="description"]')).toHaveLength(1)
  })

  test('SEO: la página dice cuál es su dirección canónica (hay /privacidad y /privacidad.html con lo mismo)', async () => {
    const { doc } = await render(path)
    expect(doc.querySelector('link[rel="canonical"]')?.getAttribute('href') ?? null, 'falta <link rel="canonical">').not.toBeNull()
  })

  test('estructura: un solo h1, títulos sin saltos de nivel y un banner, un main y un pie', async () => {
    const { doc } = await render(path)
    expect(doc.querySelectorAll('h1')).toHaveLength(1)
    const niveles = [...doc.querySelectorAll('h1,h2,h3,h4,h5,h6')].map((h) => Number(h.tagName[1]))
    for (let i = 1; i < niveles.length; i++) {
      expect(niveles[i]! - niveles[i - 1]!, `salto de h${niveles[i - 1]} a h${niveles[i]}`).toBeLessThanOrEqual(1)
    }
    expect(doc.querySelectorAll('body > header, body > * > header').length).toBe(1)
    expect(doc.querySelectorAll('main')).toHaveLength(1)
    expect(doc.querySelectorAll('footer')).toHaveLength(1)
    // h1 dentro de main: el banner solo lleva la marca.
    expect(doc.querySelector('main h1')).not.toBeNull()
  })

  test('cada enlace tiene nombre, cada imagen tiene alt y no hay ids repetidos ni aria-labelledby rotos', async () => {
    const { doc } = await render(path)
    for (const a of doc.querySelectorAll('a')) {
      const nombre = texto(a) || a.getAttribute('aria-label') || [...a.querySelectorAll('img')].map((i) => i.alt).join('')
      expect(nombre, a.outerHTML.slice(0, 120)).not.toBe('')
      expect(a.getAttribute('href'), a.outerHTML.slice(0, 120)).toBeTruthy()
    }
    for (const img of doc.querySelectorAll('img')) expect(img.hasAttribute('alt'), img.outerHTML).toBe(true)
    const ids = [...doc.querySelectorAll('[id]')].map((e) => e.id)
    expect(new Set(ids).size, ids.join(',')).toBe(ids.length)
    for (const el of doc.querySelectorAll('[aria-labelledby]')) {
      for (const id of el.getAttribute('aria-labelledby')!.split(/\s+/)) expect(doc.getElementById(id), id).not.toBeNull()
    }
  })

  test('los enlaces externos son solo wa.me y la app; los internos llevan a páginas que existen', async () => {
    const { doc } = await render(path)
    for (const a of doc.querySelectorAll('a')) {
      const href = a.getAttribute('href')!
      if (href.startsWith('/')) expect(RUTAS, href).toContain(href)
      else if (href.startsWith('https://wa.me/')) expect(href).toBe(WHATSAPP_URL)
      else expect(href.startsWith(`${APP_URL}/`), href).toBe(true)
    }
  })

  test('tamaño: el HTML pesa menos de 60 KB', async () => {
    const { html } = await render(path)
    expect(new TextEncoder().encode(html).length).toBeLessThan(60_000)
  })
})

describe('LANDING_APP_URL raras en renderPage', () => {
  const enlaces = (doc: Document) =>
    [...doc.querySelectorAll('a')].filter((a) => /Crear cuenta gratis|Ingresar/.test(texto(a))).map((a) => a.getAttribute('href')!)

  test('comillas y <> en la URL quedan escapadas: no rompen el atributo', async () => {
    const { html, doc } = await render('/', { appUrl: 'https://app.ejemplo.pe/"><script>alert(1)</script><a x="' })
    expect(html).not.toMatch(/<script/i)
    for (const h of enlaces(doc)) expect(h.startsWith('https://app.ejemplo.pe/"><script>')).toBe(true)
  })

  test('con ruta y barras al final: "/registro" queda bajo la ruta y sin "//"', async () => {
    const { doc } = await render('/', { appUrl: 'https://ejemplo.pe/app///' })
    expect(enlaces(doc)).toContain('https://ejemplo.pe/app/registro')
    expect(enlaces(doc)).toContain('https://ejemplo.pe/app/ingresar')
  })

  test('con ?query o #hash: el enlace sigue llevando a /registro', async () => {
    for (const url of ['https://app.ejemplo.pe/?utm_source=landing', 'https://app.ejemplo.pe/#inicio']) {
      const { doc } = await render('/', { appUrl: url })
      for (const h of enlaces(doc)) expect(new URL(h).pathname, `${url} → ${h}`).toMatch(/\/(registro|ingresar)$/)
    }
  })

  test('javascript: no llega a un href aunque se llame a renderPage sin pasar por prerender.mjs', async () => {
    for (const url of ['javascript:alert(1)', ' JaVaScRiPt:alert(1)', 'data:text/html,<script>alert(1)</script>']) {
      let html: string
      try {
        ;({ html } = await render('/', { appUrl: url }))
      } catch {
        continue // rechazarla es correcto
      }
      const doc = new DOMParser().parseFromString(html, 'text/html')
      for (const a of doc.querySelectorAll('a')) {
        const href = a.getAttribute('href')!.trim()
        // React 19 swaps a javascript: URL for one that only throws: that is safe.
        if (/^javascript:throw new Error\('React has blocked/.test(href)) continue
        expect(href, url).not.toMatch(/^(javascript|data):/i)
      }
    }
  })
})

describe('marcadores de datos pendientes ([RUC]…)', () => {
  test('cada <Missing> de las páginas legales aparece en findPlaceholders', async () => {
    const fuente = readFileSync(resolve(import.meta.dirname, '../pages/Legal.tsx'), 'utf8')
    const marcados = [...fuente.matchAll(/<Missing>([^<]+)<\/Missing>/g)].map((m) => `[${m[1]}]`)
    expect(marcados.length).toBeGreaterThan(0)
    const hallados = new Set<string>()
    for (const p of PAGES) for (const x of findPlaceholders((await render(p.path)).html)) hallados.add(x)
    for (const m of new Set(marcados)) expect([...hallados], m).toContain(m)
  })

  test.each([
    ['empieza en minúscula', '<p>[nombre del representante legal]</p>'],
    ['más de 41 caracteres', '<p>[Nombre completo del representante legal de la empresa]</p>'],
    ['con un espacio al inicio', '<p>[ RUC ]</p>'],
    ['interpolado por React', '<p>[<!-- -->RUC<!-- -->]</p>'],
  ])('un marcador que %s también se detecta', (_caso, html) => {
    expect(findPlaceholders(html)).not.toEqual([])
  })

  test('el aviso "Texto provisional" bloquea la publicación igual que [RUC] (si se borran los [ ], la página sigue siendo provisional)', async () => {
    const { html } = await render('/privacidad')
    const sinCorchetes = html.replace(/\[([^\]]*)\]/g, '$1')
    expect(texto(new DOMParser().parseFromString(sinCorchetes, 'text/html').body)).toMatch(/Texto provisional/)
    expect(findPlaceholders(sinCorchetes), 'una página que se dice provisional pasa LANDING_PUBLICAR=1').not.toEqual([])
  })
})
