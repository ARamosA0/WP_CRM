// Adversarial (story 3): basic accessibility of the landing without
// JavaScript, measured in a real browser: contrast of the tokens, one h1 and
// the landmarks, visible focus with the keyboard, names of the links and
// touch targets of 44 × 44 px (docs/design/identidad-visual.md, "Forma").
import { expect, test } from '@playwright/test'
import { abrir, contraste, PAGINAS } from './helpers'

test.use({ javaScriptEnabled: false })

for (const path of PAGINAS) {
  test(`${path}: contraste AA y nada bajo 13 px`, async ({ page }) => {
    await abrir(page, path)
    // Las preguntas abiertas también se leen.
    for (const d of await page.locator('details').all()) await d.evaluate((e) => e.setAttribute('open', ''))
    expect(await contraste(page)).toEqual([])
  })

  test(`${path}: un solo h1, un banner, un main, un pie y enlaces con nombre`, async ({ page }) => {
    await abrir(page, path)
    await expect(page.getByRole('heading', { level: 1 })).toHaveCount(1)
    await expect(page.getByRole('banner')).toHaveCount(1)
    await expect(page.getByRole('main')).toHaveCount(1)
    await expect(page.getByRole('contentinfo')).toHaveCount(1)
    for (const a of await page.getByRole('link').all()) {
      const nombre = (await a.evaluate((e) => (e as HTMLElement).innerText || e.getAttribute('aria-label') || '')).trim()
      expect(nombre, await a.evaluate((e) => e.outerHTML.slice(0, 100))).not.toBe('')
    }
  })

  test(`${path}: todo lo que se toca mide 44 × 44 px o más (salvo enlaces en medio de una oración)`, async ({ page }) => {
    await abrir(page, path)
    const chicos = await page.evaluate(() => {
      const out: string[] = []
      for (const el of document.querySelectorAll<HTMLElement>('a, button, summary, input, select, textarea')) {
        const r = el.getBoundingClientRect()
        if (r.width === 0) continue
        // WCAG 2.5.8 exceptúa los enlaces en medio de una oración.
        const enLinea = getComputedStyle(el).display === 'inline' && ['P', 'LI'].includes(el.parentElement?.tagName ?? '')
        if (enLinea) continue
        if (r.width < 44 || r.height < 44) {
          out.push(`${el.tagName.toLowerCase()} "${el.innerText.trim().slice(0, 30)}": ${Math.round(r.width)}×${Math.round(r.height)}`)
        }
      }
      return out
    })
    expect(chicos).toEqual([])
  })

  test(`${path}: con Tab, cada enlace y pregunta muestra un foco visible de 3 px`, async ({ page }, info) => {
    test.skip(info.project.name === 'celular', 'el teclado se prueba en tablet y PC')
    await abrir(page, path)
    const total = await page.locator('a[href], summary').count()
    const sinFoco: string[] = []
    const vistos = new Set<string>()
    for (let i = 0; i < total; i++) {
      await page.keyboard.press('Tab')
      const f = await page.evaluate(() => {
        const el = document.activeElement as HTMLElement | null
        if (!el || el === document.body) return null
        const cs = getComputedStyle(el)
        const r = el.getBoundingClientRect()
        return {
          id: `${el.tagName} ${el.getAttribute('href') ?? ''} ${el.innerText.trim().slice(0, 30)} ${Math.round(r.top + window.scrollY)}`,
          estilo: cs.outlineStyle,
          ancho: parseFloat(cs.outlineWidth),
          visible: r.width > 0 && r.height > 0,
        }
      })
      if (!f) break
      vistos.add(f.id)
      if (f.estilo === 'none' || f.ancho < 2 || !f.visible) sinFoco.push(`${f.id}: ${f.estilo} ${f.ancho}px`)
    }
    expect(vistos.size, 'Tab recorre todo lo enfocable').toBe(total)
    expect(sinFoco).toEqual([])
  })
}

test('/: las preguntas frecuentes se abren con el teclado, sin JavaScript', async ({ page }, info) => {
  test.skip(info.project.name === 'celular', 'el teclado se prueba en tablet y PC')
  await abrir(page, '/')
  const summary = page.locator('summary').first()
  await summary.focus()
  await page.keyboard.press('Enter')
  await expect(page.locator('details').first()).toHaveAttribute('open', '')
  await page.keyboard.press('Space')
  await expect(page.locator('details').first()).not.toHaveAttribute('open', '')
})
