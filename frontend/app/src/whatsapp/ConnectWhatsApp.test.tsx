import { screen, waitFor } from '@testing-library/react'
import { afterEach, expect, test } from 'vitest'
import { installFakeFacebook, uninstallFakeFacebook } from '../test/fakeFacebook'
import { connectWhatsApp, mockApi, sentTo, signIn, SIGNUP_CODE } from '../test/msw'
import { expectAlert, expectPath, renderAt } from '../test/renderAt'

// Story 2, criteria 1 and 2: connecting WhatsApp from the app.

mockApi()
afterEach(uninstallFakeFacebook)

const finish = { kind: 'finish', code: SIGNUP_CODE, wabaId: 'waba-lupita', phoneNumberId: 'pn-lupita' } as const

test('Hoy invita a conectar WhatsApp mientras el negocio no tiene número', async () => {
  signIn()
  const { user, router } = renderAt('/hoy')
  await user.click(await screen.findByRole('link', { name: 'Conectar WhatsApp' }))
  await expectPath(router, '/mas/whatsapp')
})

test('Más muestra el número conectado y Hoy ya no invita a conectar', async () => {
  signIn()
  connectWhatsApp()
  const { router } = renderAt('/mas')
  expect(await screen.findByText('+51 987 654 321')).toBeInTheDocument()
  expect(screen.getByText('WhatsApp conectado')).toBeInTheDocument()

  await router.navigate('/hoy')
  expect(await screen.findByText('Hola, Lupita')).toBeInTheDocument()
  await waitFor(() => expect(sentTo('GET', '/api/channels/whatsapp').length).toBeGreaterThan(0))
  expect(screen.queryByRole('link', { name: 'Conectar WhatsApp' })).not.toBeInTheDocument()
})

test('quien usa WhatsApp normal ve cómo pasarse a WhatsApp Business antes de conectar', async () => {
  signIn()
  const fb = installFakeFacebook(finish)
  const { user } = renderAt('/mas/whatsapp')

  await user.click(await screen.findByRole('button', { name: 'No, uso WhatsApp normal' }))
  expect(screen.getByRole('heading', { name: 'Pásate a WhatsApp Business' })).toBeInTheDocument()
  expect(screen.getByText(/conservas tu número y tus chats/i)).toBeInTheDocument()
  expect(screen.queryByRole('button', { name: 'Conectar WhatsApp' })).not.toBeInTheDocument()
  expect(fb.logins).toHaveLength(0)

  await user.click(screen.getByRole('button', { name: 'Ya uso WhatsApp Business' }))
  expect(await screen.findByRole('button', { name: 'Conectar WhatsApp' })).toBeInTheDocument()
  expect(fb.logins).toHaveLength(0)
})

test('al conectar, la app envía el código y el número de Meta y muestra el número conectado', async () => {
  signIn()
  const fb = installFakeFacebook(finish)
  const { user } = renderAt('/mas/whatsapp')

  await user.click(await screen.findByRole('button', { name: 'Sí, uso WhatsApp Business' }))
  await user.click(screen.getByRole('button', { name: 'Conectar WhatsApp' }))

  expect(await screen.findByText('WhatsApp conectado')).toBeInTheDocument()
  expect(screen.getByText('+51 987 654 321')).toBeInTheDocument()
  expect(fb.inits).toEqual([expect.objectContaining({ appId: '1000000000000001', version: 'v26.0' })])
  expect(fb.logins).toEqual([
    expect.objectContaining({
      config_id: '2000000000000002',
      response_type: 'code',
      override_default_response_type: true,
      extras: expect.objectContaining({ featureType: 'whatsapp_business_app_onboarding', sessionInfoVersion: '3' }),
    }),
  ])
  const sent = sentTo('POST', '/api/channels/whatsapp/connect')
  expect(sent).toHaveLength(1)
  // The account comes from Facebook's own event, never from another page.
  expect(JSON.parse(await sent[0]!.body)).toEqual({ code: SIGNUP_CODE, waba_id: 'waba-lupita', phone_number_id: 'pn-lupita' })
})

test('si el dueño cancela, la app se lo dice y puede intentarlo de nuevo', async () => {
  signIn()
  const fb = installFakeFacebook({ kind: 'cancel' })
  const { user } = renderAt('/mas/whatsapp')
  await user.click(await screen.findByRole('button', { name: 'Sí, uso WhatsApp Business' }))
  await user.click(screen.getByRole('button', { name: 'Conectar WhatsApp' }))

  await expectAlert('No terminaste de conectar tu WhatsApp. Cuando quieras, inténtalo de nuevo.')
  expect(sentTo('POST', '/api/channels/whatsapp/connect')).toHaveLength(0)

  fb.next = finish
  await user.click(screen.getByRole('button', { name: 'Conectar WhatsApp' }))
  expect(await screen.findByText('WhatsApp conectado')).toBeInTheDocument()
})

test('si Meta o NIMBRA no logran conectar, la app lo dice y puede intentarlo de nuevo', async () => {
  signIn()
  const fb = installFakeFacebook({ kind: 'error', message: 'Something went wrong' })
  const { user } = renderAt('/mas/whatsapp')
  await user.click(await screen.findByRole('button', { name: 'Sí, uso WhatsApp Business' }))
  await user.click(screen.getByRole('button', { name: 'Conectar WhatsApp' }))
  await expectAlert('No pudimos conectar tu WhatsApp. Intenta de nuevo.')

  // The code expired before NIMBRA used it: the API refuses it.
  fb.next = { ...finish, code: 'codigo-vencido' }
  await user.click(screen.getByRole('button', { name: 'Conectar WhatsApp' }))
  await waitFor(() => expect(sentTo('POST', '/api/channels/whatsapp/connect')).toHaveLength(1))
  await expectAlert('No pudimos conectar tu WhatsApp. Intenta de nuevo.')

  fb.next = finish
  await user.click(screen.getByRole('button', { name: 'Conectar WhatsApp' }))
  expect(await screen.findByText('WhatsApp conectado')).toBeInTheDocument()
})
