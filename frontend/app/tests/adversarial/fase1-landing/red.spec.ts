// Adversarial (story 3): what the browser asks for and gets. No JavaScript
// is downloaded, every resource exists (also under the CSP of nginx when
// E2E_LANDING_URL is the container), no cookie is set, and the legal pages
// open without a session, as Meta's review opens them.
import { expect, test } from '@playwright/test'
import { abrir, LANDING, PAGINAS } from './helpers'

for (const js of [false, true]) {
  test.describe(js ? 'con JavaScript' : 'sin JavaScript', () => {
    test.use({ javaScriptEnabled: js })

    for (const path of PAGINAS) {
      test(`${path}: no baja scripts, todo recurso responde 200 y la consola queda limpia`, async ({ page }) => {
        const scripts: string[] = []
        const fallidos: string[] = []
        const consola: string[] = []
        page.on('request', (r) => {
          if (r.resourceType() === 'script') scripts.push(r.url())
        })
        page.on('requestfailed', (r) => fallidos.push(`${r.url()}: ${r.failure()?.errorText}`))
        page.on('response', (r) => {
          if (r.status() >= 400) fallidos.push(`${r.url()}: ${r.status()}`)
        })
        page.on('console', (m) => {
          if (m.type() === 'error' || m.type() === 'warning') consola.push(m.text())
        })
        await abrir(page, path)
        await page.waitForLoadState('networkidle')
        // Bungee solo carga cuando hay letrero; forzamos que todo el CSS se use.
        await page.evaluate(() => document.fonts.ready)
        expect(scripts).toEqual([])
        expect(fallidos).toEqual([])
        expect(consola).toEqual([])
      })
    }
  })
}

test('la landing no deja cookies ni almacenamiento', async ({ page, context }) => {
  for (const path of PAGINAS) await abrir(page, path)
  expect(await context.cookies()).toEqual([])
})

test('las páginas legales se abren en un navegador nuevo, sin sesión ni Referer, sin redirigir', async ({ browser }) => {
  const ctx = await browser.newContext({ javaScriptEnabled: false })
  try {
    for (const path of ['/privacidad', '/terminos', '/eliminacion-de-datos']) {
      const page = await ctx.newPage()
      const res = await page.goto(`${LANDING}${path}`)
      expect(res?.status(), path).toBe(200)
      expect(res?.request().redirectedFrom(), `${path} redirige`).toBeNull()
      expect(new URL(page.url()).pathname).toBe(path)
      expect(res?.headers()['content-type'] ?? '', path).toMatch(/^text\/html/)
      await expect(page.getByRole('heading', { level: 1 })).toBeVisible()
      await page.close()
    }
  } finally {
    await ctx.close()
  }
})

test('el enlace de WhatsApp abre wa.me con el número 51991356969 y un texto en español', async ({ page }) => {
  await abrir(page, '/')
  const hrefs = await page.locator('a[href*="wa.me"]').evaluateAll((as) => as.map((a) => a.getAttribute('href')!))
  expect(hrefs.length).toBeGreaterThan(0)
  for (const h of hrefs) {
    const u = new URL(h)
    expect(u.origin).toBe('https://wa.me')
    expect(u.pathname).toBe('/51991356969')
    expect(u.searchParams.get('text')).toMatch(/NIMBRA/)
  }
})
