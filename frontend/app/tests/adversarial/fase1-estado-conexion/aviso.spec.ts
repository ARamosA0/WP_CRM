// Adversarial (story 7) against the real stack of scripts/e2e.sh: the API,
// receptor and workers with the fake Graph API (E2E_FAKEMETA_URL). Meta
// disconnects the number through account_update; the fixed notice must be
// on every screen without breaking it: at 320 px, with the text at 200 %,
// with the keyboard (the focus never hidden behind the notice), with AA
// contrast, and it goes away once the owner reconnects.
import { expect, test, type Page, type TestInfo } from '@playwright/test'
import { auditarIdentidad, desbordeHorizontal, esperarPantalla, textoAl200 } from '../fase0-frontend-base/helpers'

const fakeMeta = process.env.E2E_FAKEMETA_URL ?? 'http://127.0.0.1:8090'
const ORIGIN = new URL(process.env.E2E_BASE_URL ?? 'http://localhost:4173').origin

const FAKE_SDK = `
  window.FB = {
    init: function () {},
    login: function (callback) {
      var s = window.__signup;
      setTimeout(function () {
        window.dispatchEvent(new MessageEvent('message', {
          origin: 'https://www.facebook.com',
          data: JSON.stringify({ type: 'WA_EMBEDDED_SIGNUP', event: 'FINISH_WHATSAPP_BUSINESS_APP_ONBOARDING',
            data: { waba_id: s.waba_id, phone_number_id: s.phone_number_id }, version: 3 })
        }));
        callback({ authResponse: { code: s.code }, status: 'connected' });
      }, 50);
    }
  };
  if (window.fbAsyncInit) window.fbAsyncInit();
`

type Signup = { code: string; waba_id: string; phone_number_id: string; display_phone_number: string }

let seq = 0

// negocioDesconectado opens an account and connects its number through the
// API (the session stays in page's context), and makes Meta disconnect it
// through the receptor and the workers.
async function negocioDesconectado(page: Page, info: TestInfo): Promise<Signup> {
  seq += 1
  const run = `adv7-${Date.now()}-${seq}-${info.project.name}-${info.workerIndex}`
  const s: Signup = {
    code: `codigo-${run}`,
    waba_id: `waba-${run}`,
    phone_number_id: `pn-${run}`,
    display_phone_number: `+51 9${String(Date.now()).slice(-8)}`,
  }
  expect((await page.request.post(`${fakeMeta}/_fake/signups`, { data: { ...s, verified_name: 'Zapatería Lupita' } })).status()).toBe(204)
  const su = await page.request.post('/api/auth/signup', {
    headers: { Origin: ORIGIN },
    data: { business_name: 'Zapatería Lupita', business_type: 'zapateria', owner_name: 'Lupita', email: `${run}@example.com`, password: 'ñandú-2026' },
  })
  expect(su.status(), await su.text()).toBe(201)
  const c = await page.request.post('/api/channels/whatsapp/connect', {
    headers: { Origin: ORIGIN },
    data: { code: s.code, waba_id: s.waba_id, phone_number_id: s.phone_number_id },
  })
  expect(c.status(), await c.text()).toBe(200)
  // A time a little ahead counts as the time it arrives: after the connection.
  const at = new Date(Date.now() + 5_000).toISOString()
  const res = await page.request.post(`${fakeMeta}/_fake/account_updates`, {
    data: { waba_id: s.waba_id, event: 'PARTNER_REMOVED', reason: 'PRIMARY_INACTIVITY', at },
  })
  expect(res.status(), await res.text()).toBe(204)
  await expect
    .poll(async () => ((await (await page.request.get('/api/channels/whatsapp')).json()) as { disconnected?: boolean }).disconnected, {
      message: 'Meta desconectó el número',
      timeout: 30_000,
    })
    .toBe(true)
  return s
}

const aviso = (page: Page) => page.getByRole('alert').filter({ hasText: 'Tu WhatsApp se desconectó' })

const SECCIONES = ['/hoy', '/chats', '/clientes', '/mas'] as const

const soloCelular = () => test.skip(test.info().project.name !== 'celular', 'fija su propio viewport')

for (const caso of [
  { nombre: '320 × 568', w: 320, h: 568, zoom: false },
  { nombre: '320 × 568 con texto al 200 %', w: 320, h: 568, zoom: true },
  { nombre: 'celular apaisado 568 × 320', w: 568, h: 320, zoom: false },
]) {
  test(`${caso.nombre}: el aviso sale en cada sección, no desborda y deja ver la pantalla`, async ({ page }, info) => {
    soloCelular()
    await negocioDesconectado(page, info)
    await page.setViewportSize({ width: caso.w, height: caso.h })
    // control: the same section as if the number were connected.
    let control = false
    await page.route('**/api/channels/whatsapp', (route) =>
      control
        ? route.fulfill({ json: { connected: true, display_phone_number: '+51 987 654 321', verified_name: 'Zapatería Lupita' } })
        : route.continue(),
    )
    for (const path of SECCIONES) {
      control = true
      await page.goto(path)
      await esperarPantalla(page)
      if (caso.zoom) await textoAl200(page)
      const sinAviso = await desbordeHorizontal(page)
      control = false
      await page.goto(path)
      await esperarPantalla(page)
      if (caso.zoom) await textoAl200(page)
      await expect(aviso(page), path).toBeVisible()
      expect.soft(await desbordeHorizontal(page), `${path}: el aviso agrega scroll horizontal (sin aviso: ${sinAviso})`).toBeLessThanOrEqual(sinAviso)
      const reconectar = (await aviso(page).getByRole('link', { name: 'Reconectar' }).boundingBox())!
      expect.soft(reconectar.height, `${path}: alto de "Reconectar"`).toBeGreaterThanOrEqual(44)
      expect.soft(reconectar.x + reconectar.width, `${path}: "Reconectar" dentro de la pantalla`).toBeLessThanOrEqual(caso.w)
      // Scrolled down, the fixed notice and the bottom bar together must
      // leave at least half of the screen to read the section.
      await page.evaluate(() => window.scrollTo(0, document.documentElement.scrollHeight))
      const [banda, barra] = await page.evaluate(() => {
        const a = [...document.querySelectorAll('[role="alert"]')].find((x) => x.textContent?.includes('Tu WhatsApp se desconectó'))!
        const r = a.getBoundingClientRect()
        const n = document.querySelector('nav')!.getBoundingClientRect()
        return [
          { top: r.top, bottom: r.bottom, alto: r.height },
          { top: n.top, alto: n.height },
        ]
      })
      const visible = Math.max(0, barra.top - Math.max(0, banda.bottom))
      expect.soft(
        visible,
        `${path}: con el aviso fijo (${Math.round(banda.alto)} px) y la barra (${Math.round(barra.alto)} px) quedan ${Math.round(visible)} de ${caso.h} px para la pantalla`,
      ).toBeGreaterThanOrEqual(caso.h / 2)
    }
  })
}

// WCAG 2.4.11: the element with the focus is never entirely hidden behind
// the fixed notice, going forward or backward with the keyboard.
for (const caso of [
  { nombre: '320 × 568', w: 320, h: 568, zoom: false },
  { nombre: 'celular apaisado 568 × 320', w: 568, h: 320, zoom: false },
  { nombre: '320 × 568 con texto al 200 %', w: 320, h: 568, zoom: true },
]) {
  test(`el foco no queda tapado por el aviso fijo (${caso.nombre})`, async ({ page }, info) => {
    soloCelular()
    await negocioDesconectado(page, info)
    await page.setViewportSize({ width: caso.w, height: caso.h })
    await page.goto('/mas')
    await esperarPantalla(page)
    if (caso.zoom) await textoAl200(page)
    await expect(aviso(page)).toBeVisible()
    const tapados: string[] = []
    const revisar = async (tecla: string) => {
      await page.keyboard.press(tecla)
      const r = await page.evaluate(() => {
        const el = document.activeElement as HTMLElement | null
        if (!el || el === document.body) return null
        const a = [...document.querySelectorAll('[role="alert"]')].find((x) => x.textContent?.includes('Tu WhatsApp se desconectó'))
        if (!a || a.contains(el)) return null
        const e = el.getBoundingClientRect()
        const b = a.getBoundingClientRect()
        // Entirely hidden: its whole height is under the notice (which spans
        // the width of the section).
        const entero = e.top >= b.top - 0.5 && e.bottom <= b.bottom + 0.5
        return { nombre: (el.textContent ?? el.tagName).trim().slice(0, 30), entero }
      })
      if (r?.entero) tapados.push(`${tecla}: "${r.nombre}"`)
    }
    for (let i = 0; i < 12; i++) await revisar('Tab')
    for (let i = 0; i < 12; i++) await revisar('Shift+Tab')
    expect(tapados, 'controles con el foco enteramente debajo del aviso fijo').toEqual([])
  })
}

test('el aviso cumple el contraste AA y la identidad, con el texto al 200 % también', async ({ page }, info) => {
  soloCelular()
  await negocioDesconectado(page, info)
  for (const zoom of [false, true]) {
    await page.goto('/hoy')
    await esperarPantalla(page)
    if (zoom) await textoAl200(page)
    await expect(aviso(page)).toBeVisible()
    const fallas = (await auditarIdentidad(page)).filter((f) => /Tu WhatsApp|Los mensajes de tus clientes|Reconectar/.test(f))
    expect(fallas, `aviso (texto ${zoom ? '200' : '100'} %)`).toEqual([])
  }
})

test('el aviso de los 10 días tampoco desborda a 320 px con el texto al 200 %', async ({ page }, info) => {
  soloCelular()
  await negocioDesconectado(page, info)
  let idle = false
  await page.route('**/api/channels/whatsapp', (route) =>
    route.fulfill({
      json: { connected: true, display_phone_number: '+51 987 654 321', verified_name: 'Zapatería Lupita', ...(idle ? { phone_idle: true } : {}) },
    }),
  )
  await page.setViewportSize({ width: 320, height: 568 })
  for (const path of SECCIONES) {
    // Control: the same section without any notice.
    idle = false
    await page.goto(path)
    await esperarPantalla(page)
    await textoAl200(page)
    const sinAviso = await desbordeHorizontal(page)
    idle = true
    await page.goto(path)
    await esperarPantalla(page)
    await textoAl200(page)
    const status = page.getByRole('status', { name: 'Aviso de WhatsApp' })
    await expect(status, path).toContainText('Abre WhatsApp en tu celular para no desconectarte')
    const caja = (await status.boundingBox())!
    expect.soft(caja.x + caja.width, `${path}: el aviso termina dentro de la pantalla`).toBeLessThanOrEqual(320)
    expect.soft(await desbordeHorizontal(page), `${path}: el aviso agrega scroll horizontal (sin aviso: ${sinAviso})`).toBeLessThanOrEqual(sinAviso)
    const fallas = (await auditarIdentidad(page)).filter((f) => /Abre WhatsApp|Si WhatsApp Business/.test(f))
    expect.soft(fallas, path).toEqual([])
  }
})

test('desde el aviso, "Reconectar" con Embedded Signup lo quita de todas las secciones sin recargar', async ({ page }, info) => {
  const s = await negocioDesconectado(page, info)
  const again = { ...s, code: `${s.code}-otra-vez` }
  expect((await page.request.post(`${fakeMeta}/_fake/signups`, { data: { ...again, verified_name: 'Zapatería Lupita' } })).status()).toBe(204)
  await page.route('https://connect.facebook.net/**', (route) => route.fulfill({ contentType: 'application/javascript', body: FAKE_SDK }))
  await page.addInitScript((x) => {
    ;(window as unknown as { __signup: unknown }).__signup = x
  }, again)
  await page.goto('/chats')
  await expect(aviso(page)).toBeVisible()
  await aviso(page).getByRole('link', { name: 'Reconectar' }).click()
  await expect(page).toHaveURL(/\/mas\/whatsapp$/)
  await page.getByRole('button', { name: 'Reconectar' }).click()
  await expect(page.getByText('WhatsApp conectado')).toBeVisible()
  for (const name of ['Hoy', 'Chats', 'Clientes', 'Más']) {
    await page.getByRole('navigation', { name: 'Principal' }).getByRole('link', { name }).click()
    await esperarPantalla(page)
    await expect(page.getByText('Tu WhatsApp se desconectó'), name).toHaveCount(0)
  }
})
