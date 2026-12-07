// Helpers of the adversarial tests of story 3 (feature/fase1-landing): they
// render the pages as the build does (renderPage) and read the HTML the way
// a browser without JavaScript would.
import { CATALOG, type Catalog, type Plan } from '../catalog'
import { renderPage } from '../render'

export const APP_URL = 'https://app.ejemplo.pe'
export const CSS = '/assets/landing-adv.css'

export async function render(path: string, opts: { catalog?: Catalog; appUrl?: string } = {}) {
  const html = await renderPage(path, { appUrl: opts.appUrl ?? APP_URL, cssHref: CSS, catalog: opts.catalog })
  const doc = new DOMParser().parseFromString(html, 'text/html')
  return { html, doc }
}

export function plan(cambios: Partial<Plan> = {}): Plan {
  return {
    code: 'plan-x',
    name: 'Plan X',
    monthly_price: 30,
    included_users: 2,
    extra_user_price: 5,
    adds: ['Algo'],
    ...cambios,
  }
}

export function catalogo(...plans: Plan[]): Catalog {
  return { currency: 'PEN', plans }
}

export const GRATIS = CATALOG.plans[0]!

// texto is the visible text of an element with the spaces collapsed (the
// NBSP of "S/ 30" becomes a plain space).
export function texto(el: Element | null | undefined): string {
  return (el?.textContent ?? '').replace(/\s+/g, ' ').trim()
}

// pregunta is the answer of the FAQ whose question matches q.
export function pregunta(doc: Document, q: RegExp): string {
  const d = [...doc.querySelectorAll('details')].find((x) => q.test(texto(x.querySelector('summary'))))
  return texto(d?.querySelector('p'))
}

// usuariosAdicionales is the sentence of the prices section about extra users.
export function usuariosAdicionales(doc: Document): string {
  return texto([...doc.querySelectorAll('p')].find((p) => /usuario adicional/.test(p.textContent ?? '')))
}
