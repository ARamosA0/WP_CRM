// Adversarial (story 2, criterion 1): "Si la conexión falla o la cancela,
// la app se lo dice y puede intentarlo de nuevo." The Facebook SDK may
// never arrive (a stalled mobile network, a blocker that answers with an
// empty script): the owner must not be left with a disabled button and
// "Termina los pasos en la ventana de Meta…" forever.
import { act, screen } from '@testing-library/react'
import { http, HttpResponse } from 'msw'
import { afterEach, beforeEach, expect, test, vi } from 'vitest'
import { installFakeFacebook, uninstallFakeFacebook } from '../../../src/test/fakeFacebook'
import { mockApi, sentTo, server, signIn, SIGNUP_CODE } from '../../../src/test/msw'
import { renderAt } from '../../../src/test/renderAt'

mockApi()
beforeEach(() => vi.useFakeTimers({ shouldAdvanceTime: true }))
afterEach(() => {
  vi.useRealTimers()
  uninstallFakeFacebook()
  document.querySelectorAll('script[src*="connect.facebook.net"]').forEach((s) => s.remove())
})

test('si el SDK de Facebook nunca carga, en un minuto la app lo dice y deja intentarlo de nuevo', async () => {
  signIn()
  // No window.FB: jsdom never fetches the script, like a stalled network.
  const { user } = renderAt('/mas/whatsapp')
  await user.click(await screen.findByRole('button', { name: 'Sí, uso WhatsApp Business' }))
  const boton = screen.getByRole('button', { name: 'Conectar WhatsApp' })
  await user.click(boton)
  expect(await screen.findByText('Termina los pasos en la ventana de Meta…')).toBeInTheDocument()

  await act(() => vi.advanceTimersByTimeAsync(60_000))

  expect(boton, 'el botón vuelve a estar disponible').toBeEnabled()
  expect(screen.queryByText('Termina los pasos en la ventana de Meta…')).not.toBeInTheDocument()
  expect(screen.getByRole('alert')).toHaveTextContent(/intent/i)
}, 20_000)

test('un error interno del connect no muestra el mensaje crudo del servidor', async () => {
  signIn()
  installFakeFacebook({ kind: 'finish', code: SIGNUP_CODE, wabaId: 'waba-lupita', phoneNumberId: 'pn-lupita' })
  server.use(
    http.post('/api/channels/whatsapp/connect', () =>
      HttpResponse.json({ error: { code: 'internal', message: 'pq: client_secret=abc graph de Meta' } }, { status: 500 }),
    ),
  )
  const { user } = renderAt('/mas/whatsapp')
  await user.click(await screen.findByRole('button', { name: 'Sí, uso WhatsApp Business' }))
  await user.click(screen.getByRole('button', { name: 'Conectar WhatsApp' }))
  expect(await screen.findByText('No pudimos conectar tu WhatsApp. Intenta de nuevo.')).toBeInTheDocument()
  expect(document.body.textContent).not.toMatch(/client_secret|graph de Meta/)
  expect(screen.getByRole('button', { name: 'Conectar WhatsApp' })).toBeEnabled()
})

test('doble toque en "Conectar WhatsApp" abre Embedded Signup una sola vez', async () => {
  signIn()
  const fake = installFakeFacebook({ kind: 'finish', code: SIGNUP_CODE, wabaId: 'waba-lupita', phoneNumberId: 'pn-lupita' })
  const { user } = renderAt('/mas/whatsapp')
  await user.click(await screen.findByRole('button', { name: 'Sí, uso WhatsApp Business' }))
  const boton = screen.getByRole('button', { name: 'Conectar WhatsApp' })
  await user.dblClick(boton)
  expect(await screen.findByText('WhatsApp conectado')).toBeInTheDocument()
  expect(fake.logins).toHaveLength(1)
  expect(sentTo('POST', '/api/channels/whatsapp/connect')).toHaveLength(1)
})
