// Helpers of the adversarial Playwright specs of story 3 (feature/fase1-landing).
// They run against the landing that scripts/e2e.sh serves (E2E_LANDING_URL,
// :4174 by default); they also work against the nginx container of the
// full profile (E2E_LANDING_URL=http://localhost:8089).
import { expect, type Page } from '@playwright/test'

export const LANDING = (process.env.E2E_LANDING_URL ?? 'http://localhost:4174').replace(/\/+$/, '')
export const PAGINAS = ['/', '/privacidad', '/terminos', '/eliminacion-de-datos'] as const

export async function abrir(page: Page, path: string) {
  const res = await page.goto(`${LANDING}${path}`)
  expect(res?.status(), `${path}`).toBe(200)
  await expect(page.getByRole('heading', { level: 1 })).toBeVisible()
}

// textoAl200 emulates the browser's text size at 200 %: the landing's sizes
// are in rem, so they follow the root font size. It goes through the CSSOM
// (not a <style>, which page.addStyleTag cannot add without JavaScript and
// the CSP of nginx would block).
export async function textoAl200(page: Page) {
  await page.evaluate(() => document.documentElement.style.setProperty('font-size', '200%', 'important'))
}

export function desbordeHorizontal(page: Page): Promise<number> {
  return page.evaluate(() => document.documentElement.scrollWidth - document.documentElement.clientWidth)
}

// recortados lists the elements that hide part of their content: they clip
// (overflow hidden/clip) and their content is wider than they are, or a
// descendant with text sticks out of the viewport.
export function recortados(page: Page): Promise<string[]> {
  return page.evaluate(() => {
    const out: string[] = []
    const vw = document.documentElement.clientWidth
    for (const el of document.querySelectorAll<HTMLElement>('body *')) {
      const cs = getComputedStyle(el)
      const nombre = `${el.tagName.toLowerCase()} "${(el.textContent ?? '').trim().replace(/\s+/g, ' ').slice(0, 40)}"`
      if (['hidden', 'clip'].includes(cs.overflowX) && el.scrollWidth > el.clientWidth + 1) {
        out.push(`${nombre}: recorta ${el.scrollWidth - el.clientWidth}px`)
      }
      const tieneTexto = [...el.childNodes].some((n) => n.nodeType === Node.TEXT_NODE && n.textContent!.trim() !== '')
      if (tieneTexto) {
        const r = el.getBoundingClientRect()
        if (r.width > 0 && (r.right > vw + 1 || r.left < -1)) out.push(`${nombre}: sale de la pantalla (${Math.round(r.left)}–${Math.round(r.right)} de ${vw})`)
      }
    }
    return out
  })
}

// contraste lists the texts under WCAG AA (4.5, or 3 for large text) and
// under 13 px (docs/design/identidad-visual.md).
export function contraste(page: Page): Promise<string[]> {
  return page.evaluate(() => {
    const out: string[] = []
    const parse = (c: string): number[] | null => {
      const m = /^rgba?\((\d+(?:\.\d+)?),\s*(\d+(?:\.\d+)?),\s*(\d+(?:\.\d+)?)(?:,\s*(\d+(?:\.\d+)?))?\)$/.exec(c)
      return m ? [Number(m[1]), Number(m[2]), Number(m[3]), m[4] === undefined ? 1 : Number(m[4])] : null
    }
    const lum = (rgb: number[]) => {
      const f = (v: number) => {
        const c = v / 255
        return c <= 0.03928 ? c / 12.92 : ((c + 0.055) / 1.055) ** 2.4
      }
      return 0.2126 * f(rgb[0]!) + 0.7152 * f(rgb[1]!) + 0.0722 * f(rgb[2]!)
    }
    const fondo = (el: Element): number[] | null => {
      for (let e: Element | null = el; e; e = e.parentElement) {
        const bg = parse(getComputedStyle(e).backgroundColor)
        if (bg === null) return null
        if (bg[3]! > 0) return bg
      }
      return parse(getComputedStyle(document.documentElement).backgroundColor)
    }
    for (const el of document.querySelectorAll<HTMLElement>('body *')) {
      const cs = getComputedStyle(el)
      const tieneTexto = [...el.childNodes].some((n) => n.nodeType === Node.TEXT_NODE && n.textContent!.trim() !== '')
      const r = el.getBoundingClientRect()
      if (!tieneTexto || r.width === 0 || cs.visibility === 'hidden') continue
      const texto = el.textContent!.trim().slice(0, 30)
      const px = parseFloat(cs.fontSize)
      if (px < 13) out.push(`"${texto}": ${px}px (< 13)`)
      const fg = parse(cs.color)
      const bg = fondo(el)
      if (!fg || !bg) {
        out.push(`"${texto}": color sin leer (${cs.color})`)
        continue
      }
      const [a, b] = [lum(fg), lum(bg)].sort((x, y) => y - x) as [number, number]
      const ratio = (a + 0.05) / (b + 0.05)
      const grande = px >= 24 || (px >= 18.66 && Number(cs.fontWeight) >= 700)
      if (ratio < (grande ? 3 : 4.5)) out.push(`"${texto}": contraste ${ratio.toFixed(2)}`)
    }
    return out
  })
}

// cssDeLaLanding is the stylesheet the built landing links to.
export async function cssDeLaLanding(page: Page): Promise<string> {
  const html = await (await page.request.get(`${LANDING}/`)).text()
  const href = /<link rel="stylesheet" href="([^"]+)"/.exec(html)?.[1]
  expect(href, 'la landing enlaza su CSS').toBeTruthy()
  return href!
}

type Plan = {
  code: string
  name: string
  monthly_price: number
  included_users: number
  extra_user_price: number
  adds: string[]
}

// conCatalogo serves, at LANDING + path, the page rendered by the landing's
// own SSR build (frontend/landing/dist-ssr, made by `npm run build -w
// landing`) with another catalog, and opens it with the real CSS.
export async function conCatalogo(page: Page, plans: Plan[], path = '/adv-catalogo') {
  const ruta: string = new URL('../../../../landing/dist-ssr/render.js', import.meta.url).href
  const mod = (await import(/* @vite-ignore */ ruta)) as {
    renderPage: (p: string, o: { appUrl: string; cssHref: string; catalog: unknown }) => Promise<string>
  }
  const cssHref = await cssDeLaLanding(page)
  const html = await mod.renderPage('/', { appUrl: 'https://app.ejemplo.pe', cssHref, catalog: { currency: 'PEN', plans } })
  await page.route(`${LANDING}${path}`, (r) => r.fulfill({ status: 200, contentType: 'text/html; charset=utf-8', body: html }))
  await page.goto(`${LANDING}${path}`)
  await expect(page.getByRole('heading', { level: 1 })).toBeVisible()
}
