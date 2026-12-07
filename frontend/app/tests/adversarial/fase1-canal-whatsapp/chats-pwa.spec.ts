// Adversarial (story 2) against the real stack of scripts/e2e.sh: the API,
// receptor and workers with the fake Graph API (E2E_FAKEMETA_URL). On
// phone, tablet and PC: names and texts from strangers (very long, emoji,
// right-to-left, HTML) never overflow the screen nor run as HTML; the last
// message is never hidden under the bottom bar; another business cannot
// open a conversation by its URL; and without a session Chats asks to sign
// in.
import { expect, test, type APIRequestContext, type Page, type TestInfo } from '@playwright/test'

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

// conectarNegocioNuevo opens an account through the API (its session stays
// in page's context) and connects WhatsApp through the screens.
async function conectarNegocioNuevo(page: Page, info: TestInfo): Promise<Signup> {
  seq += 1
  const run = `adv-${Date.now()}-${seq}-${info.project.name}-${info.workerIndex}`
  const s: Signup = {
    code: `codigo-${run}`,
    waba_id: `waba-${run}`,
    phone_number_id: `pn-${run}`,
    display_phone_number: `+51 9${String(Date.now()).slice(-8)}`,
  }
  const res = await page.request.post(`${fakeMeta}/_fake/signups`, { data: { ...s, verified_name: 'Bodega 🛒 مريم' } })
  expect(res.status()).toBe(204)
  const su = await page.request.post('/api/auth/signup', {
    headers: { Origin: ORIGIN },
    data: { business_name: 'Bodega Adversaria', business_type: 'bodega', owner_name: 'Lucho', email: `${run}@example.com`, password: 'ñandú-2026' },
  })
  expect(su.status(), await su.text()).toBe(201)

  await page.route('https://connect.facebook.net/**', (route) => route.fulfill({ contentType: 'application/javascript', body: FAKE_SDK }))
  await page.addInitScript((x) => {
    ;(window as unknown as { __signup: unknown }).__signup = x
  }, s)
  await page.goto('/mas/whatsapp')
  await page.getByRole('button', { name: 'Sí, uso WhatsApp Business' }).click()
  await page.getByRole('button', { name: 'Conectar WhatsApp' }).click()
  await expect(page.getByText('WhatsApp conectado')).toBeVisible()
  return s
}

async function escribe(request: APIRequestContext, s: Signup, m: Record<string, unknown>) {
  const res = await request.post(`${fakeMeta}/_fake/messages`, { data: { phone_number_id: s.phone_number_id, type: 'text', ...m } })
  expect(res.status(), await res.text()).toBe(204)
}

async function sinDesborde(page: Page, donde: string) {
  const { scroll, ancho } = await page.evaluate(() => ({ scroll: document.documentElement.scrollWidth, ancho: window.innerWidth }))
  expect(scroll, `${donde}: la página se desborda a lo ancho (${scroll} > ${ancho})`).toBeLessThanOrEqual(ancho)
}

const LARGO = '😀'.repeat(120) + ' Rosa'
const RTL = '\u202eanuR\u202c'
const HTML = '<img src=x onerror="window.__pwned=1">'
const SIN_ESPACIOS = 'a'.repeat(4000)

test('Chats con nombres y textos extremos no se desborda ni ejecuta HTML', async ({ page, request }, info) => {
  const s = await conectarNegocioNuevo(page, info)
  const t = Math.floor(Date.now() / 1000)
  await escribe(request, s, { wamid: `wamid.l.${s.code}`, bsuid: 'PE.l', phone: '51900000001', name: LARGO, text: SIN_ESPACIOS, at: new Date((t - 30) * 1000) })
  await escribe(request, s, { wamid: `wamid.r.${s.code}`, bsuid: 'PE.r', name: RTL, text: 'derecha a izquierda', at: new Date((t - 20) * 1000) })
  await escribe(request, s, { wamid: `wamid.h.${s.code}`, bsuid: 'PE.h', name: HTML, text: '<script>window.__pwned=2</script>', at: new Date((t - 10) * 1000) })

  await page.getByRole('link', { name: 'Ver Chats' }).click()
  const lista = page.getByRole('list', { name: 'Conversaciones' })
  await expect(lista.getByRole('listitem')).toHaveCount(3, { timeout: 20_000 })
  await expect(lista.getByText(HTML, { exact: true })).toBeVisible()
  await sinDesborde(page, 'lista')
  expect(await page.evaluate(() => (window as unknown as { __pwned?: number }).__pwned)).toBeUndefined()
  expect(await lista.locator('img, script').count()).toBe(0)

  await lista.getByRole('link', { name: /Rosa/ }).click()
  await expect(page.getByRole('list', { name: 'Mensajes' }).getByRole('listitem')).toHaveCount(1)
  await sinDesborde(page, 'conversación')
})

test.describe.configure({ timeout: 90_000 })

// A person sends a burst (an album of 30 photos, or 30 short lines). Chats
// asks every 5 s, so everything should be on screen within about 10 s of
// Meta delivering the last one.
test('una ráfaga de 30 mensajes de una persona aparece en Chats en menos de 10 s', async ({ page, request }, info) => {
  const s = await conectarNegocioNuevo(page, info)
  await page.getByRole('link', { name: 'Ver Chats' }).click()
  await escribe(request, s, { wamid: `wamid.r0.${s.code}`, bsuid: `PE.r.${s.code}`, name: 'Ráfaga', text: 'mensaje 0' })
  await page.getByRole('list', { name: 'Conversaciones' }).getByRole('link', { name: /Ráfaga/ }).click({ timeout: 20_000 })
  const t = Math.floor(Date.now() / 1000)
  for (let i = 1; i <= 30; i++) {
    await escribe(request, s, { wamid: `wamid.r${i}.${s.code}`, bsuid: `PE.r.${s.code}`, name: 'Ráfaga', type: 'image', text: `foto ${i}`, at: new Date((t + i) * 1000) })
  }
  const desde = Date.now()
  const msgs = page.getByRole('list', { name: 'Mensajes' }).getByRole('listitem')
  await expect(msgs).toHaveCount(31, { timeout: 60_000 })
  const espera = Date.now() - desde
  expect(espera, `la ráfaga tardó ${espera} ms en verse completa`).toBeLessThanOrEqual(10_000)
})

test('el último mensaje de una conversación larga no queda bajo la barra inferior', async ({ page, request }, info) => {
  const s = await conectarNegocioNuevo(page, info)
  const t = Math.floor(Date.now() / 1000)
  for (let i = 0; i < 25; i++) {
    await escribe(request, s, { wamid: `wamid.${i}.${s.code}`, bsuid: `PE.x.${s.code}`, name: 'Rosa', text: `mensaje ${i}`, at: new Date((t - 100 + i) * 1000) })
  }
  await page.getByRole('link', { name: 'Ver Chats' }).click()
  await page.getByRole('list', { name: 'Conversaciones' }).getByRole('link', { name: /Rosa/ }).click({ timeout: 20_000 })
  const msgs = page.getByRole('list', { name: 'Mensajes' }).getByRole('listitem')
  await expect(msgs).toHaveCount(25, { timeout: 60_000 })
  await page.evaluate(() => window.scrollTo(0, document.documentElement.scrollHeight))
  const ultimo = await msgs.last().boundingBox()
  const nav = await page.getByRole('navigation', { name: 'Principal' }).boundingBox()
  expect(ultimo && nav).toBeTruthy()
  if (info.project.name !== 'pc') {
    expect(ultimo!.y + ultimo!.height, 'el último mensaje queda tapado por la barra').toBeLessThanOrEqual(nav!.y)
  }
})

test('otro negocio no abre una conversación ajena por su URL, y sin sesión pide ingresar', async ({ page, request, browser }, info) => {
  const s = await conectarNegocioNuevo(page, info)
  await escribe(request, s, { wamid: `wamid.priv.${s.code}`, bsuid: 'PE.p', name: 'Cliente Secreto', text: 'dato privado' })
  await page.getByRole('link', { name: 'Ver Chats' }).click()
  await page.getByRole('list', { name: 'Conversaciones' }).getByRole('link', { name: /Cliente Secreto/ }).click({ timeout: 20_000 })
  await expect(page).toHaveURL(/\/chats\/[0-9a-f-]{36}$/)
  const url = new URL(page.url()).pathname

  const otro = await browser.newContext({ baseURL: ORIGIN })
  try {
    const p2 = await otro.newPage()
    await p2.goto(url)
    await expect(p2).toHaveURL(/\/ingresar/)
    await expect(p2.getByText('dato privado')).toHaveCount(0)

    const su = await p2.request.post('/api/auth/signup', {
      headers: { Origin: ORIGIN },
      data: { business_name: 'Negocio Curioso', business_type: 'bodega', owner_name: 'Eva', email: `curioso-${s.code}@example.com`, password: 'ñandú-2026' },
    })
    expect(su.status()).toBe(201)
    await p2.goto(url)
    await expect(p2.getByText('La conversación no existe.')).toBeVisible()
    await expect(p2.getByText('dato privado')).toHaveCount(0)
    await expect(p2.getByText('Cliente Secreto')).toHaveCount(0)
  } finally {
    await otro.close()
  }
})
