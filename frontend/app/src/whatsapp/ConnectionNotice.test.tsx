import { screen, waitFor, within } from '@testing-library/react'
import { afterEach, expect, test } from 'vitest'
import { installFakeFacebook, uninstallFakeFacebook } from '../test/fakeFacebook'
import { connectWhatsApp, disconnectWhatsApp, idleWhatsApp, mockApi, sentTo, signIn, SIGNUP_CODE } from '../test/msw'
import { expectPath, renderAt } from '../test/renderAt'

// Story 7: the notices about the state of the WhatsApp connection.

mockApi()
afterEach(uninstallFakeFacebook)

const finish = { kind: 'finish', code: SIGNUP_CODE, wabaId: 'waba-lupita', phoneNumberId: 'pn-lupita' } as const

test('si Meta desconectó el WhatsApp, cada pantalla avisa y "Reconectar" lleva a reconectarlo', async () => {
  signIn()
  disconnectWhatsApp()
  const { user, router } = renderAt('/hoy')

  const notice = await screen.findByRole('alert')
  expect(notice).toHaveTextContent('Tu WhatsApp se desconectó')
  expect(notice).toHaveTextContent('Los mensajes de tus clientes no llegan a NIMBRA')

  await router.navigate('/chats')
  const onChats = await screen.findByRole('alert')
  expect(onChats).toHaveTextContent('Tu WhatsApp se desconectó')

  await user.click(within(onChats).getByRole('link', { name: 'Reconectar' }))
  await expectPath(router, '/mas/whatsapp')
})

test('el dueño reconecta desde Más y el aviso desaparece', async () => {
  signIn()
  disconnectWhatsApp()
  const fb = installFakeFacebook(finish)
  const { user, router } = renderAt('/mas/whatsapp')

  expect(await screen.findByRole('heading', { name: 'Tu WhatsApp se desconectó' })).toBeInTheDocument()
  expect(screen.getByText('+51 987 654 321')).toBeInTheDocument()
  expect(screen.queryByRole('link', { name: 'Reconectar' })).not.toBeInTheDocument()

  await user.click(screen.getByRole('button', { name: 'Reconectar' }))
  expect(await screen.findByText('WhatsApp conectado')).toBeInTheDocument()
  expect(fb.logins).toHaveLength(1)
  expect(sentTo('POST', '/api/channels/whatsapp/connect')).toHaveLength(1)

  await router.navigate('/hoy')
  expect(await screen.findByText('Hola, Lupita')).toBeInTheDocument()
  expect(screen.queryByText('Tu WhatsApp se desconectó')).not.toBeInTheDocument()
})

test('con 10 días sin mensajes desde el celular, avisa que abra WhatsApp para no desconectarse', async () => {
  signIn()
  idleWhatsApp()
  renderAt('/chats')

  const notice = await screen.findByRole('status', { name: 'Aviso de WhatsApp' })
  expect(notice).toHaveTextContent('Abre WhatsApp en tu celular para no desconectarte')
  expect(within(notice).queryByRole('link')).not.toBeInTheDocument()
  expect(screen.queryByRole('alert')).not.toBeInTheDocument()
})

test('con el WhatsApp conectado y en uso no hay aviso', async () => {
  signIn()
  connectWhatsApp()
  renderAt('/hoy')

  expect(await screen.findByText('Hola, Lupita')).toBeInTheDocument()
  await waitFor(() => expect(sentTo('GET', '/api/channels/whatsapp').length).toBeGreaterThan(0))
  expect(screen.queryByRole('alert')).not.toBeInTheDocument()
  expect(screen.queryByRole('status', { name: 'Aviso de WhatsApp' })).not.toBeInTheDocument()
})

test('Más muestra el número desconectado y cómo reconectarlo', async () => {
  signIn()
  disconnectWhatsApp()
  const { user, router } = renderAt('/mas')

  expect(await screen.findByText('WhatsApp desconectado')).toBeInTheDocument()
  expect(screen.queryByText('WhatsApp conectado')).not.toBeInTheDocument()
  const main = screen.getByRole('main')
  await user.click(within(main).getAllByRole('link', { name: 'Reconectar' }).at(-1)!)
  await expectPath(router, '/mas/whatsapp')
})
