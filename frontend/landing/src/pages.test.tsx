// The landing as a visitor (and a search engine, and Meta's review) gets
// it: the prerendered HTML, read without running any JavaScript.
import { within } from '@testing-library/dom'
import { describe, expect, test } from 'vitest'
import type { Catalog } from './catalog'
import { findPlaceholders, PAGES, renderPage } from './render'

const APP_URL = 'https://app.ejemplo.pe'
const CSS = '/assets/landing-abc123.css'

async function open(path: string, catalog?: Catalog) {
  const html = await renderPage(path, { appUrl: APP_URL, cssHref: CSS, catalog })
  const doc = new DOMParser().parseFromString(html, 'text/html')
  // The queries by role need a window: the body goes into jsdom's document
  // (innerHTML runs no script).
  document.body.innerHTML = doc.body.innerHTML
  return { html, doc, page: within(document.body) }
}

// planItems are the plans of the list (each plan lists what it adds inside).
function planItems(page: ReturnType<typeof within>): Element[] {
  return Array.from(page.getByRole('list', { name: 'Planes' }).children)
}

test('hay cuatro páginas públicas: la landing y las tres legales', () => {
  expect(PAGES.map((p) => p.path)).toEqual(['/', '/privacidad', '/terminos', '/eliminacion-de-datos'])
})

describe.each(['/', '/privacidad', '/terminos', '/eliminacion-de-datos'])('%s', (path) => {
  test('es un documento completo en español, sin JavaScript', async () => {
    const { html, doc } = await open(path)
    expect(html.startsWith('<!DOCTYPE html>')).toBe(true)
    expect(doc.documentElement.lang).toBe('es-PE')
    expect(doc.title).toMatch(/NIMBRA/)
    expect(doc.querySelector('meta[name="description"]')?.getAttribute('content')).toBeTruthy()
    expect(doc.querySelector('meta[name="viewport"]')).not.toBeNull()
    expect(doc.querySelector('link[rel="stylesheet"]')?.getAttribute('href')).toBe(CSS)
    expect(html).not.toMatch(/<script/i)
    expect(html).not.toMatch(/\son[a-z]+=/i)
  })

  test('el pie lleva a las páginas legales y al contacto', async () => {
    const { page } = await open(path)
    const footer = within(page.getByRole('contentinfo'))
    expect(footer.getByRole('link', { name: 'Política de privacidad' })).toHaveAttribute('href', '/privacidad')
    expect(footer.getByRole('link', { name: 'Términos y condiciones' })).toHaveAttribute('href', '/terminos')
    expect(footer.getByRole('link', { name: 'Eliminación de datos' })).toHaveAttribute('href', '/eliminacion-de-datos')
  })
})

describe('la landing', () => {
  test('muestra la marca NIMBRA con su lema y qué hace', async () => {
    const { page } = await open('/')
    const banner = within(page.getByRole('banner'))
    expect(banner.getByText('NIMBRA')).toBeInTheDocument()
    expect(banner.getByText('Conecta. Organiza. Crece.')).toBeInTheDocument()
    expect(page.getByRole('heading', { level: 1 })).toHaveTextContent(/WhatsApp/)
  })

  test('muestra todos los servicios', async () => {
    const { doc } = await open('/')
    const text = doc.body.textContent ?? ''
    for (const service of [
      'WhatsApp',
      'vendedores',
      'Instagram',
      'Messenger',
      'enlaces de origen',
      'almacenamiento',
      'reportes',
      'automatizaciones',
      'editor',
      'IA',
    ]) {
      expect(text.toLowerCase(), service).toContain(service.toLowerCase())
    }
  })

  test('muestra los planes del dueño del producto: precio al mes en soles, usuarios y lo que agrega', async () => {
    const { page } = await open('/')
    const plans = planItems(page)
    expect(plans).toHaveLength(4)
    const [gratis, p30, p60, p90] = plans.map((p) => p.textContent ?? '')
    expect(gratis).toMatch(/Gratis/)
    expect(gratis).toMatch(/S\/\s?0\b/)
    expect(gratis).toMatch(/1 usuario\b/)
    expect(gratis).toMatch(/Chats/)
    expect(p30).toMatch(/S\/\s?30 al mes/)
    expect(p30).toMatch(/2 usuarios/)
    expect(p30).toMatch(/Reportes completos/)
    expect(p60).toMatch(/S\/\s?60 al mes/)
    expect(p60).toMatch(/4 usuarios/)
    expect(p60).toMatch(/Instagram/)
    expect(p90).toMatch(/S\/\s?90 al mes/)
    expect(p90).toMatch(/6 usuarios/)
    expect(p90).toMatch(/IA/)
    expect(page.getByText(/usuario adicional/i)).toHaveTextContent(/S\/\s?10.*S\/\s?5|S\/\s?5.*S\/\s?10/)
  })

  test('los planes se leen del catálogo', async () => {
    const catalog: Catalog = {
      currency: 'PEN',
      plans: [
        { code: 'gratis', name: 'Gratis', monthly_price: 0, included_users: 1, extra_user_price: 12, adds: ['Chats'] },
        { code: 'plan-45', name: 'Plan 45', monthly_price: 45, included_users: 3, extra_user_price: 7, adds: ['Algo nuevo'] },
      ],
    }
    const { page } = await open('/', catalog)
    const plans = planItems(page)
    expect(plans).toHaveLength(2)
    expect(plans[1]).toHaveTextContent(/Plan 45/)
    expect(plans[1]).toHaveTextContent(/S\/\s?45 al mes/)
    expect(plans[1]).toHaveTextContent(/3 usuarios/)
    expect(plans[1]).toHaveTextContent(/Algo nuevo/)
  })

  test('responde las preguntas frecuentes sin JavaScript', async () => {
    const { page, doc } = await open('/')
    expect(page.getByRole('heading', { name: 'Preguntas frecuentes' })).toBeInTheDocument()
    const questions = doc.querySelectorAll('details')
    expect(questions.length).toBeGreaterThanOrEqual(4)
    for (const q of questions) {
      expect(q.querySelector('summary')?.textContent).toMatch(/\?$/)
      expect(q.textContent!.length).toBeGreaterThan(q.querySelector('summary')!.textContent!.length + 20)
    }
  })

  test('"Crear cuenta gratis" lleva al registro de la app', async () => {
    const { page } = await open('/')
    const links = page.getAllByRole('link', { name: 'Crear cuenta gratis' })
    expect(links.length).toBeGreaterThanOrEqual(1)
    for (const l of links) expect(l).toHaveAttribute('href', `${APP_URL}/registro`)
  })

  test('el contacto abre WhatsApp con el número de la plataforma', async () => {
    const { page } = await open('/')
    const contact = page.getAllByRole('link', { name: /Escríbenos por WhatsApp/ })
    expect(contact.length).toBeGreaterThanOrEqual(1)
    for (const l of contact) expect(l.getAttribute('href')).toMatch(/^https:\/\/wa\.me\/51991356969(\?|$)/)
  })
})

describe('las páginas legales', () => {
  test.each([
    ['/privacidad', 'Política de privacidad'],
    ['/terminos', 'Términos y condiciones'],
    ['/eliminacion-de-datos', 'Eliminación de datos'],
  ])('%s se lee sin sesión, dice que es provisional y vuelve a la landing', async (path, title) => {
    const { page } = await open(path)
    expect(page.getByRole('heading', { level: 1 })).toHaveTextContent(title)
    expect(page.getByText(/provisional/i, { selector: 'p' })).toBeInTheDocument()
    expect(within(page.getByRole('banner')).getByRole('link', { name: /NIMBRA/ })).toHaveAttribute('href', '/')
  })

  test('la de eliminación de datos explica cómo borrar la cuenta y los datos de un cliente', async () => {
    const { doc } = await open('/eliminacion-de-datos')
    const text = doc.body.textContent ?? ''
    expect(text).toMatch(/borrar (tu|la) cuenta/i)
    expect(text).toMatch(/datos de un cliente/i)
  })

  test('mientras sean provisionales, tienen marcadores que impiden publicarlas', async () => {
    const { html } = await open('/privacidad')
    expect(findPlaceholders(html)).toEqual(expect.arrayContaining(['[Razón social]', '[RUC]', '[Dirección]', '[Correo de contacto]']))
    expect(findPlaceholders('<p>Todo listo.</p>')).toEqual([])
  })
})
