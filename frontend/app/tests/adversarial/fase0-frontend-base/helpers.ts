// Helpers of the adversarial Playwright specs of Hito C (fase0-frontend-base).
// They run against the real stack of scripts/e2e.sh: the app on :4173 with
// /api proxied to the API.
import { expect, type Page, type Request, type TestInfo } from '@playwright/test'

export const CLAVE = 'ñandú-2026'

// The API only takes mutating requests from the app's own origin.
const ORIGIN = new URL(process.env.E2E_BASE_URL ?? 'http://localhost:4173').origin

let seq = 0

// correoNuevo is an address no run has used yet.
export function correoNuevo(info: TestInfo, caso: string): string {
  seq += 1
  return `adv+${Date.now()}-${seq}-${caso}-${info.project.name}-${info.workerIndex}@example.com`
}

export type Cuenta = { negocio: string; nombre: string; correo: string; clave: string }

// crearCuentaPorApi opens an account (and its session, in the page's
// browser context) straight through the API, to set up a test quickly.
export async function crearCuentaPorApi(page: Page, info: TestInfo, cambios: Partial<Cuenta> = {}): Promise<Cuenta> {
  const c: Cuenta = {
    negocio: 'Zapatería Lupita',
    nombre: 'Lupita',
    correo: correoNuevo(info, 'api'),
    clave: CLAVE,
    ...cambios,
  }
  const res = await page.request.post('/api/auth/signup', {
    headers: { Origin: ORIGIN },
    data: { business_name: c.negocio, business_type: 'zapateria', owner_name: c.nombre, email: c.correo, password: c.clave },
  })
  expect(res.status(), `signup por API: ${await res.text()}`).toBe(201)
  return c
}

// llenarRegistro fills /registro (already open) through the UI.
export async function llenarRegistro(page: Page, c: Cuenta) {
  await page.getByLabel('Nombre de tu negocio').fill(c.negocio)
  await page.getByLabel('Giro').selectOption({ label: 'Zapatería' })
  await page.getByLabel('Tu nombre').fill(c.nombre)
  await page.getByLabel('Correo').fill(c.correo)
  await page.getByLabel('Contraseña').fill(c.clave)
}

// contarPeticiones records the requests the page sends to a method and path.
export function contarPeticiones(page: Page, method: string, path: string): Request[] {
  const vistas: Request[] = []
  page.on('request', (r) => {
    if (r.method() === method && new URL(r.url()).pathname === path) vistas.push(r)
  })
  return vistas
}

// desbordeHorizontal is how many CSS px the page is wider than its viewport
// (0 when nothing forces a horizontal scroll).
export function desbordeHorizontal(page: Page): Promise<number> {
  return page.evaluate(() => document.documentElement.scrollWidth - document.documentElement.clientWidth)
}

// textoAl200 emulates the browser's text size at 200 %: every size of the
// app is in rem, so it follows the root font size, as with the browser's
// font size setting.
export async function textoAl200(page: Page) {
  await page.addStyleTag({ content: 'html { font-size: 200% !important; }' })
}

export const SECCIONES = ['/hoy', '/chats', '/clientes', '/mas'] as const
export const PUBLICAS = ['/registro', '/ingresar', '/recuperar', '/restablecer?token=x'] as const

// esperarPantalla waits until the page shows its level-1 title.
export async function esperarPantalla(page: Page) {
  await expect(page.getByRole('heading', { level: 1 })).toBeVisible()
}

// auditarIdentidad lists what on screen breaks the identity rules: AA text
// contrast (WCAG 2.x, as src/styles/contrast.ts), text under 13 px, italics,
// shadows, and Bungee or capitals outside the sign.
export async function auditarIdentidad(page: Page) {
  return page.evaluate(() => {
    const out: string[] = []
    const parse = (c: string): [number, number, number, number] | null => {
      const m = /^rgba?\((\d+(?:\.\d+)?),\s*(\d+(?:\.\d+)?),\s*(\d+(?:\.\d+)?)(?:,\s*(\d+(?:\.\d+)?))?\)$/.exec(c)
      return m ? [Number(m[1]), Number(m[2]), Number(m[3]), m[4] === undefined ? 1 : Number(m[4])] : null
    }
    const lum = ([r, g, b]: number[]) => {
      const f = (v: number) => {
        const c = v / 255
        return c <= 0.03928 ? c / 12.92 : ((c + 0.055) / 1.055) ** 2.4
      }
      return 0.2126 * f(r!) + 0.7152 * f(g!) + 0.0722 * f(b!)
    }
    const fondo = (el: Element): [number, number, number, number] | null => {
      for (let e: Element | null = el; e; e = e.parentElement) {
        const bg = parse(getComputedStyle(e).backgroundColor)
        if (bg === null) return null
        if (bg[3] > 0) return bg
      }
      return parse(getComputedStyle(document.documentElement).backgroundColor)
    }
    for (const el of document.querySelectorAll<HTMLElement>('body *')) {
      const cs = getComputedStyle(el)
      if (cs.boxShadow !== 'none') out.push(`${el.tagName}: sombra ${cs.boxShadow}`)
      const r = el.getBoundingClientRect()
      const tieneTexto = [...el.childNodes].some((n) => n.nodeType === Node.TEXT_NODE && n.textContent!.trim() !== '')
      if (!tieneTexto || r.width === 0 || cs.visibility === 'hidden' || el.closest('svg, option')) continue
      const texto = el.textContent!.trim().slice(0, 30)
      const px = parseFloat(cs.fontSize)
      if (px < 13) out.push(`"${texto}": ${px}px (< 13)`)
      if (cs.fontStyle === 'italic') out.push(`"${texto}": cursiva`)
      const esLetrero = (el.tagName === 'H1' && el.closest('header') !== null) || texto === 'Casero'
      if (cs.textTransform === 'uppercase' && !esLetrero) out.push(`"${texto}": mayúsculas fuera del letrero`)
      if (/^\s*"?Bungee/.test(cs.fontFamily) && !esLetrero) out.push(`"${texto}": Bungee fuera del letrero`)
      const fg = parse(cs.color)
      const bg = fondo(el)
      if (!fg || !bg) {
        out.push(`"${texto}": color sin leer (${cs.color})`)
        continue
      }
      const [a, b] = [lum(fg), lum(bg)].sort((x, y) => y - x) as [number, number]
      const ratio = (a + 0.05) / (b + 0.05)
      const grande = px >= 24 || (px >= 18.66 && Number(cs.fontWeight) >= 700)
      if (ratio < (grande ? 3 : 4.5)) out.push(`"${texto}": contraste ${ratio.toFixed(2)} (${cs.color} sobre ${bg.join(',')})`)
    }
    return out
  })
}
