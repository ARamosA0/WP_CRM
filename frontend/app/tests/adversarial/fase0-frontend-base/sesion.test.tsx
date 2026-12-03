// Adversarial: leaving and coming back as someone else.
import { screen } from '@testing-library/react'
import { http, HttpResponse } from 'msw'
import { expect, test } from 'vitest'
import type { Profile } from '../../../src/auth/useSession'
import { lupita, mockApi, sentTo, server, signIn } from '../../../src/test/msw'
import { expectPath, renderAt } from '../../../src/test/renderAt'

mockApi()

test('doble clic en "Cerrar sesión" lleva a /ingresar sin mostrar ningún error', async () => {
  signIn()
  const { user, router } = renderAt('/mas')
  await user.dblClick(await screen.findByRole('button', { name: 'Cerrar sesión' }))
  await expectPath(router, '/ingresar')
  expect(await screen.findByRole('button', { name: 'Ingresar' })).toBeInTheDocument()
  expect(screen.queryByText(/error|conexión/i)).not.toBeInTheDocument()
  expect(sentTo('POST', '/api/auth/logout').length).toBeGreaterThanOrEqual(1)
})

test('tras cerrar sesión, entrar con otra cuenta saluda a la nueva y nunca a la anterior', async () => {
  const pepe: Profile = {
    user: { id: '11111111-2222-4333-8444-555555555555', name: 'Pepe', email: 'pepe@example.com' },
    organization: { id: '66666666-7777-4888-8999-000000000000', name: 'Sastrería Don Pepe', business_type: 'sastreria' },
  }
  signIn(lupita)
  const { user, router } = renderAt('/mas')
  await user.click(await screen.findByRole('button', { name: 'Cerrar sesión' }))
  await expectPath(router, '/ingresar')

  server.use(
    http.post('/api/auth/login', () => {
      signIn(pepe)
      return HttpResponse.json(pepe)
    }),
  )
  await user.type(await screen.findByLabelText('Correo'), pepe.user.email)
  await user.type(screen.getByLabelText('Contraseña'), 'clave-de-pepe')
  await user.click(screen.getByRole('button', { name: 'Ingresar' }))
  await expectPath(router, '/hoy')
  expect(await screen.findByText('Hola, Pepe')).toBeInTheDocument()
  expect(screen.getByText('Sastrería Don Pepe')).toBeInTheDocument()
  expect(screen.queryByText(/Lupita/)).not.toBeInTheDocument()
})
