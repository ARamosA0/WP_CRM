// Adversarial (story 7): the notice of the WhatsApp connection. "Dado un
// número que Meta desconecta, cuando el dueño abre NIMBRA, entonces ve un
// aviso fijo con el botón Reconectar" on every screen; it goes away when
// the number is connected again; the 10-day notice never competes with it.
import { act, cleanup, screen, waitFor, within } from '@testing-library/react'
import { http, HttpResponse } from 'msw'
import { afterEach, beforeEach, expect, test, vi } from 'vitest'
import { installFakeFacebook, uninstallFakeFacebook } from '../../../src/test/fakeFacebook'
import {
  connectWhatsApp,
  disconnectWhatsApp,
  LUPITA_NUMBER,
  mockApi,
  sentTo,
  server,
  signIn,
  SIGNUP_CODE,
} from '../../../src/test/msw'
import { expectPath, renderAt } from '../../../src/test/renderAt'

mockApi()
beforeEach(() => vi.useFakeTimers({ shouldAdvanceTime: true }))
afterEach(() => {
  vi.useRealTimers()
  uninstallFakeFacebook()
})

const ROSA = '3f2b8c1a-0d4e-4f6a-9b8c-7d6e5f4a3b2c'

// avisos returns the alerts that tell the number got disconnected.
function avisos() {
  return screen.queryAllByRole('alert').filter((a) => a.textContent?.includes('Tu WhatsApp se desconectó'))
}

function conversacionVacia() {
  server.use(http.get('/api/conversations/:id/messages', () => HttpResponse.json({ messages: [] })))
}

test('el aviso de desconexión sale en cada pantalla, también en una conversación y en Clientes, y lleva a reconectar', async () => {
  signIn()
  disconnectWhatsApp()
  conversacionVacia()
  for (const path of ['/hoy', '/chats', `/chats/${ROSA}`, '/clientes', '/clientes/embudo', '/mas', '/una-ruta-que-no-existe']) {
    const { user, router } = renderAt(path)
    await waitFor(() => expect(avisos(), `aviso en ${path}`).toHaveLength(1))
    const link = within(avisos()[0]!).getByRole('link', { name: 'Reconectar' })
    await user.click(link)
    await expectPath(router, '/mas/whatsapp')
    expect(avisos(), `en /mas/whatsapp (desde ${path}) la página es el aviso`).toHaveLength(0)
    cleanup()
  }
})

test.each(['/mas/whatsapp/', '/Mas/WhatsApp'])(
  'en %s (la página de reconectar escrita de otra forma) el aviso no se repite encima de la página',
  async (path) => {
    signIn()
    disconnectWhatsApp()
    renderAt(path)
    expect(await screen.findByRole('heading', { name: 'Tu WhatsApp se desconectó' })).toBeInTheDocument()
    expect(avisos(), 'el aviso fijo con "Reconectar" que lleva a la misma página').toHaveLength(0)
  },
)

test('si Meta ya lo reconectó mientras el dueño reconectaba (409 already_connected), la app muestra el WhatsApp conectado', async () => {
  signIn()
  disconnectWhatsApp()
  installFakeFacebook({ kind: 'finish', code: SIGNUP_CODE, wabaId: 'waba-lupita', phoneNumberId: 'pn-lupita' })
  server.use(
    http.post('/api/channels/whatsapp/connect', () => {
      // Meta's ACCOUNT_RECONNECTED was applied first.
      connectWhatsApp()
      return HttpResponse.json(
        { error: { code: 'channels.already_connected', message: 'Tu negocio ya tiene un número de WhatsApp conectado.' } },
        { status: 409 },
      )
    }),
  )
  const { user } = renderAt('/mas/whatsapp')
  await user.click(await screen.findByRole('button', { name: 'Reconectar' }))
  expect(await screen.findByText('WhatsApp conectado', undefined, { timeout: 5_000 })).toBeInTheDocument()
  expect(screen.queryByText('Tu negocio ya tiene un número de WhatsApp conectado.')).not.toBeInTheDocument()
}, 15_000)

test('con la app abierta: el aviso aparece al minuto de que Meta desconecta y se va cuando vuelve a estar conectado', async () => {
  signIn()
  connectWhatsApp()
  renderAt('/chats')
  expect(await screen.findByText('Todavía nadie te escribe.', { exact: false })).toBeInTheDocument()
  expect(avisos()).toHaveLength(0)

  disconnectWhatsApp()
  await act(() => vi.advanceTimersByTimeAsync(61_000))
  await waitFor(() => expect(avisos()).toHaveLength(1))

  connectWhatsApp()
  await act(() => vi.advanceTimersByTimeAsync(61_000))
  await waitFor(() => expect(avisos()).toHaveLength(0))
}, 15_000)

test('al volver a la app (pestaña visible otra vez) revisa la conexión en el acto', async () => {
  signIn()
  connectWhatsApp()
  renderAt('/hoy')
  expect(await screen.findByText('Hola, Lupita')).toBeInTheDocument()
  await waitFor(() => expect(sentTo('GET', '/api/channels/whatsapp').length).toBeGreaterThan(0))
  disconnectWhatsApp()
  const before = sentTo('GET', '/api/channels/whatsapp').length
  await act(async () => {
    // The browser fires it on document and it bubbles to window.
    document.dispatchEvent(new Event('visibilitychange', { bubbles: true }))
  })
  await waitFor(() => expect(sentTo('GET', '/api/channels/whatsapp').length).toBeGreaterThan(before))
  await waitFor(() => expect(avisos()).toHaveLength(1))
})

test('el aviso es el mismo al navegar: no se vuelve a anunciar en cada pantalla', async () => {
  signIn()
  disconnectWhatsApp()
  const { router } = renderAt('/hoy')
  await waitFor(() => expect(avisos()).toHaveLength(1))
  const first = avisos()[0]
  await act(() => router.navigate('/chats'))
  await act(() => router.navigate('/mas'))
  expect(avisos()[0], 'el mismo nodo role="alert"').toBe(first)
})

test('desconectado e inactivo a la vez: solo el aviso de desconexión', async () => {
  signIn()
  server.use(
    http.get('/api/channels/whatsapp', () =>
      HttpResponse.json({ connected: true, ...LUPITA_NUMBER, disconnected: true, phone_idle: true }),
    ),
  )
  renderAt('/hoy')
  await waitFor(() => expect(avisos()).toHaveLength(1))
  expect(screen.queryByRole('status', { name: 'Aviso de WhatsApp' })).not.toBeInTheDocument()
})

test('un fallo pasajero al revisar la conexión no hace desaparecer el aviso', async () => {
  signIn()
  let calls = 0
  server.use(
    http.get('/api/channels/whatsapp', () => {
      calls += 1
      return calls === 1
        ? HttpResponse.json({ connected: true, ...LUPITA_NUMBER, disconnected: true })
        : HttpResponse.error()
    }),
  )
  renderAt('/hoy')
  await waitFor(() => expect(avisos()).toHaveLength(1))
  await act(() => vi.advanceTimersByTimeAsync(61_000))
  await waitFor(() => expect(calls).toBeGreaterThan(1))
  expect(avisos()).toHaveLength(1)
}, 15_000)

test('un número con HTML se muestra como texto en el aviso y en la página de reconexión', async () => {
  signIn()
  const evil = '<img src=x onerror="window.__pwned=1">'
  server.use(
    http.get('/api/channels/whatsapp', () =>
      HttpResponse.json({ connected: true, display_phone_number: evil, verified_name: evil, disconnected: true }),
    ),
  )
  renderAt('/mas/whatsapp')
  expect(await screen.findByText(evil)).toBeInTheDocument()
  expect(document.querySelector('img[src="x"]')).toBeNull()
  expect((window as unknown as { __pwned?: number }).__pwned).toBeUndefined()
})

test('sin sesión no se pregunta por la conexión ni sale el aviso', async () => {
  disconnectWhatsApp()
  renderAt('/ingresar')
  expect(await screen.findByRole('heading', { level: 1 })).toBeInTheDocument()
  expect(sentTo('GET', '/api/channels/whatsapp')).toHaveLength(0)
  expect(avisos()).toHaveLength(0)
})
