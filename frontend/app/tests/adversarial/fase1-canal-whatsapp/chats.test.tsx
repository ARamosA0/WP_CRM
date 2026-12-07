// Adversarial (story 2, criterion 3): "el mensaje aparece en Chats sin
// recargar". The app polls every 5 s; on a phone the network drops for a
// moment all the time. One failed poll must not leave Chats frozen, nor
// tell an owner who is connected to connect WhatsApp. Names and texts from
// strangers (HTML, right-to-left overrides, emojis) are shown as text.
import { act, screen, within } from '@testing-library/react'
import { http, HttpResponse } from 'msw'
import { afterEach, beforeEach, expect, test, vi } from 'vitest'
import { connectWhatsApp, LUPITA_NUMBER, mockApi, server, signIn } from '../../../src/test/msw'
import { renderAt } from '../../../src/test/renderAt'

mockApi()
beforeEach(() => vi.useFakeTimers({ shouldAdvanceTime: true }))
afterEach(() => vi.useRealTimers())

const ROSA = '3f2b8c1a-0d4e-4f6a-9b8c-7d6e5f4a3b2c'

function conv(id: string, name: string, text: string, sentAt = '2026-12-07T15:02:00Z') {
  return { id, contact_name: name, contact_phone: '51911222333', last_message: { id: 'm-' + id, direction: 'in', type: 'text', text, sent_at: sentAt } }
}

test('un fallo pasajero al revisar la conexión no le pide a un dueño conectado que conecte WhatsApp', async () => {
  signIn()
  let calls = 0
  server.use(
    http.get('/api/channels/whatsapp', () => {
      calls += 1
      return calls === 1 ? HttpResponse.error() : HttpResponse.json({ connected: true, ...LUPITA_NUMBER })
    }),
    http.get('/api/conversations', () => HttpResponse.json({ conversations: [conv(ROSA, 'Rosa Quispe', 'Hola')] })),
  )
  renderAt('/chats')
  await act(() => vi.advanceTimersByTimeAsync(20_000))
  expect(screen.queryByRole('link', { name: 'Conectar WhatsApp' }), 'invita a conectar a quien ya está conectado').not.toBeInTheDocument()
  expect(screen.queryByText('Hola'), 'Chats nunca se recupera del fallo').toBeInTheDocument()
}, 20_000)

test('un fallo pasajero en la conversación abierta no la borra ni detiene la actualización', async () => {
  signIn()
  connectWhatsApp()
  let fail = false
  let msgs = [{ id: 'm1', direction: 'in', type: 'text', text: 'Hola', sent_at: '2026-12-07T15:00:00Z' }]
  server.use(
    http.get('/api/conversations', () => HttpResponse.json({ conversations: [conv(ROSA, 'Rosa Quispe', 'Hola')] })),
    http.get(`/api/conversations/${ROSA}/messages`, () => (fail ? HttpResponse.error() : HttpResponse.json({ messages: msgs }))),
  )
  renderAt(`/chats/${ROSA}`)
  const lista = await screen.findByRole('list', { name: 'Mensajes' })
  expect(within(lista).getByText('Hola')).toBeInTheDocument()

  // The signal drops during one poll, then comes back with a new message.
  fail = true
  await act(() => vi.advanceTimersByTimeAsync(5_500))
  fail = false
  msgs = [...msgs, { id: 'm2', direction: 'in', type: 'text', text: '¿Siguen ahí?', sent_at: '2026-12-07T15:01:00Z' }]
  await act(() => vi.advanceTimersByTimeAsync(15_000))

  expect(screen.queryByRole('list', { name: 'Mensajes' }), 'la conversación desapareció tras un fallo').toBeInTheDocument()
  expect(screen.queryByText('¿Siguen ahí?'), 'la conversación dejó de actualizarse').toBeInTheDocument()
}, 20_000)

test('nombres y textos con HTML, RTL y emojis se muestran como texto', async () => {
  signIn()
  connectWhatsApp()
  const html = '<img src=x onerror="window.__pwned=1">'
  const rtl = '\u202eanuR\u202c'
  const emoji = '👩🏽\u200d💻 Rosa 🇵🇪'
  server.use(
    http.get('/api/conversations', () =>
      HttpResponse.json({
        conversations: [
          conv(ROSA, html, '<b>negrita</b>'),
          conv('9a8b7c6d-5e4f-4a3b-8c2d-1e0f9a8b7c6d', rtl, 'texto'),
          conv('1a8b7c6d-5e4f-4a3b-8c2d-1e0f9a8b7c6d', emoji, 'x'.repeat(5000)),
        ],
      }),
    ),
  )
  renderAt('/chats')
  const lista = await screen.findByRole('list', { name: 'Conversaciones' })
  expect(within(lista).getByText(html)).toBeInTheDocument()
  expect(within(lista).getByText('<b>negrita</b>')).toBeInTheDocument()
  expect(within(lista).getByText(emoji)).toBeInTheDocument()
  expect(lista.querySelector('img, b')).toBeNull()
  expect((window as unknown as { __pwned?: number }).__pwned).toBeUndefined()
})
