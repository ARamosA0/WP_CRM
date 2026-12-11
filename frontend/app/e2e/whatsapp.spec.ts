import { expect, test, type APIRequestContext, type Page, type TestInfo } from '@playwright/test'

// Story 2 end to end: the real API, receptor and workers, against the fake
// Graph API (backend/tests/fakemeta, started by scripts/e2e.sh). The
// Facebook SDK is replaced by a fake FB that finishes Embedded Signup with
// the code the fake Graph API knows.

const fakeMeta = process.env.E2E_FAKEMETA_URL ?? 'http://127.0.0.1:8090'

// The fake SDK: FB.login answers like Embedded Signup, sending the
// WA_EMBEDDED_SIGNUP event from Facebook's origin.
const FAKE_SDK = `
  window.FB = {
    init: function () {},
    login: function (callback) {
      var s = window.__signup;
      setTimeout(function () {
        window.dispatchEvent(new MessageEvent('message', {
          origin: 'https://www.facebook.com',
          data: JSON.stringify({
            type: 'WA_EMBEDDED_SIGNUP',
            event: 'FINISH_WHATSAPP_BUSINESS_APP_ONBOARDING',
            data: { waba_id: s.waba_id, phone_number_id: s.phone_number_id },
            version: 3
          })
        }));
        callback({ authResponse: { code: s.code }, status: 'connected' });
      }, 50);
    }
  };
  if (window.fbAsyncInit) window.fbAsyncInit();
`

type Signup = { code: string; waba_id: string; phone_number_id: string; display_phone_number: string }

// connectNewBusiness signs up a new business and connects its WhatsApp
// through the screens, and returns its number.
async function connectNewBusiness(page: Page, request: APIRequestContext, info: TestInfo): Promise<Signup> {
  const run = `${Date.now()}-${info.project.name}-${info.workerIndex}`
  const signup: Signup = {
    code: `codigo-${run}`,
    waba_id: `waba-${run}`,
    phone_number_id: `pn-${run}`,
    display_phone_number: `+51 9${String(Date.now()).slice(-8)}`,
  }
  const res = await request.post(`${fakeMeta}/_fake/signups`, { data: { ...signup, verified_name: 'Zapatería Lupita' } })
  expect(res.status(), 'la Graph API falsa registra el alta').toBe(204)

  await page.route('https://connect.facebook.net/**', (route) =>
    route.fulfill({ contentType: 'application/javascript', body: FAKE_SDK }),
  )
  await page.addInitScript((s) => {
    ;(window as unknown as { __signup: unknown }).__signup = s
  }, signup)

  await page.goto('/registro')
  await page.getByLabel('Nombre de tu negocio').fill('Zapatería Lupita')
  await page.getByLabel('Giro').selectOption({ label: 'Zapatería' })
  await page.getByLabel('Tu nombre').fill('Lupita')
  await page.getByLabel('Correo').fill(`e2e+${run}@example.com`)
  await page.getByLabel('Contraseña').fill('ñandú-2026')
  await page.getByRole('button', { name: 'Crear cuenta gratis' }).click()
  await expect(page).toHaveURL(/\/hoy$/)

  await page.getByRole('link', { name: 'Conectar WhatsApp' }).click()
  await page.getByRole('button', { name: 'Sí, uso WhatsApp Business' }).click()
  await page.getByRole('button', { name: 'Conectar WhatsApp' }).click()
  await expect(page.getByText('WhatsApp conectado')).toBeVisible()
  await expect(page.getByText(signup.display_phone_number)).toBeVisible()
  return signup
}

// writes makes a person write to the business, through the fake Graph API
// and the real receptor; times > 1 is Meta delivering it again.
async function writes(request: APIRequestContext, s: Signup, message: Record<string, unknown>, times = 1) {
  const res = await request.post(`${fakeMeta}/_fake/messages`, {
    data: { phone_number_id: s.phone_number_id, bsuid: 'PE.1349120865530274', phone: '51911222333', name: 'Rosa Quispe', times, ...message },
  })
  expect(res.status(), await res.text()).toBe(204)
}

test('el dueño conecta su WhatsApp y Hoy deja de invitarlo a conectar', async ({ page, request }, info) => {
  const s = await connectNewBusiness(page, request, info)
  await page.getByRole('link', { name: 'Hoy' }).click()
  await expect(page.getByText('Hola, Lupita', { exact: true })).toBeVisible()
  await expect(page.getByRole('link', { name: 'Conectar WhatsApp' })).toHaveCount(0)
  await page.getByRole('link', { name: 'Más' }).click()
  await expect(page.getByText(s.display_phone_number)).toBeVisible()
})

test('un mensaje que llega aparece en Chats sin recargar, una sola vez aunque Meta lo reenvíe', async ({ page, request }, info) => {
  const s = await connectNewBusiness(page, request, info)
  await page.getByRole('link', { name: 'Ver Chats' }).click()
  await expect(page.getByText('Todavía nadie te escribe.', { exact: false })).toBeVisible()

  await writes(request, s, { wamid: `wamid.${Date.now()}`, type: 'text', text: 'Hola, ¿tienen zapatillas talla 38?' }, 2)

  const list = page.getByRole('list', { name: 'Conversaciones' })
  await expect(list.getByText('Hola, ¿tienen zapatillas talla 38?')).toBeVisible({ timeout: 20_000 })
  await expect(list.getByRole('listitem')).toHaveCount(1)
  await list.getByRole('link', { name: /Rosa Quispe/ }).click()
  const msgs = page.getByRole('list', { name: 'Mensajes' }).getByRole('listitem')
  await expect(msgs).toHaveCount(1)
  await expect(msgs.first()).toContainText('Hola, ¿tienen zapatillas talla 38?')
})

test('un mensaje con foto aparece en Chats como foto', async ({ page, request }, info) => {
  const s = await connectNewBusiness(page, request, info)
  await page.getByRole('link', { name: 'Ver Chats' }).click()

  await writes(request, s, { wamid: `wamid.foto.${Date.now()}`, type: 'image', text: '¿Lo tienen en negro?' })

  const list = page.getByRole('list', { name: 'Conversaciones' })
  await expect(list.getByText('Foto: ¿Lo tienen en negro?')).toBeVisible({ timeout: 20_000 })
})

// Story 7 end to end: Meta disconnects the number (account_update through
// the real receptor and workers), the app warns on every screen, the owner
// gets an email, and reconnecting keeps the chats.
const mailpit = process.env.E2E_MAILPIT_URL ?? 'http://127.0.0.1:8025'

test('si Meta desconecta el número, la app avisa, llega un correo y al reconectar los chats siguen', async ({ page, request }, info) => {
  const s = await connectNewBusiness(page, request, info)
  await page.getByRole('link', { name: 'Ver Chats' }).click()
  await writes(request, s, { wamid: `wamid.antes.${Date.now()}`, type: 'text', text: 'Hola, ¿tienen talla 38?' })
  const list = page.getByRole('list', { name: 'Conversaciones' })
  await expect(list.getByText('Hola, ¿tienen talla 38?')).toBeVisible({ timeout: 20_000 })

  const res = await request.post(`${fakeMeta}/_fake/account_updates`, {
    data: { waba_id: s.waba_id, event: 'PARTNER_REMOVED', reason: 'PRIMARY_INACTIVITY' },
  })
  expect(res.status(), await res.text()).toBe(204)

  // The owner sees it when coming back to NIMBRA, on every screen.
  const notice = page.getByRole('alert').filter({ hasText: 'Tu WhatsApp se desconectó' })
  await expect(async () => {
    await page.reload()
    await expect(notice).toBeVisible({ timeout: 2_000 })
  }).toPass({ timeout: 30_000 })
  await page.getByRole('link', { name: 'Hoy' }).click()
  await expect(notice).toBeVisible()

  await expect
    .poll(
      async () => {
        const inbox = (await (await request.get(`${mailpit}/api/v1/messages?limit=100`)).json()) as {
          messages: { Subject: string; Snippet: string }[]
        }
        return inbox.messages.find((m) => m.Snippet.includes(s.display_phone_number))?.Subject ?? ''
      },
      { message: 'el correo de la desconexión llega al dueño', timeout: 30_000 },
    )
    .toBe('Tu WhatsApp se desconectó de NIMBRA')

  // Reconnecting is Embedded Signup again, with a new code.
  const again = { ...s, code: `${s.code}-otra-vez` }
  const signup = await request.post(`${fakeMeta}/_fake/signups`, { data: { ...again, verified_name: 'Zapatería Lupita' } })
  expect(signup.status(), 'la Graph API falsa registra el alta').toBe(204)
  await page.evaluate((x) => {
    ;(window as unknown as { __signup: unknown }).__signup = x
  }, again)
  await notice.getByRole('link', { name: 'Reconectar' }).click()
  await page.getByRole('button', { name: 'Reconectar' }).click()
  await expect(page.getByText('WhatsApp conectado')).toBeVisible()

  await page.getByRole('link', { name: 'Ver Chats' }).click()
  await expect(list.getByText('Hola, ¿tienen talla 38?')).toBeVisible()
  await expect(page.getByText('Tu WhatsApp se desconectó')).toHaveCount(0)
})
