import { act, render, screen } from '@testing-library/react'
import { http } from 'msw'
import { MemoryRouter } from 'react-router'
import { expect, test } from 'vitest'
import { apiError, gate, mockApi, sentTo, server, signIn } from '../test/msw'
import { expectPath, renderAt } from '../test/renderAt'
import { MasPage } from './MasPage'

mockApi()

test('Más sin sesión no muestra "Cerrar sesión"', () => {
  render(
    <MemoryRouter>
      <MasPage />
    </MemoryRouter>,
  )
  expect(screen.queryByRole('button', { name: 'Cerrar sesión' })).not.toBeInTheDocument()
})

test('"Cerrar sesión" cierra la sesión en el API y lleva a /ingresar', async () => {
  signIn()
  const { user, router } = renderAt('/mas')
  await user.click(await screen.findByRole('button', { name: 'Cerrar sesión' }))
  await expectPath(router, '/ingresar')
  const logouts = sentTo('POST', '/api/auth/logout')
  expect(logouts).toHaveLength(1)
  // The API answers 415 to a POST that is not JSON, even with no body.
  expect(logouts[0]?.contentType).toMatch(/^application\/json(;|$)/i)
  expect(await screen.findByRole('button', { name: 'Ingresar' })).toBeInTheDocument()
})

test('después de cerrar sesión, volver a /hoy no muestra la app y lleva a /ingresar', async () => {
  signIn()
  const { user, router } = renderAt('/mas')
  await user.click(await screen.findByRole('button', { name: 'Cerrar sesión' }))
  await expectPath(router, '/ingresar')

  // /me answers 401 (the cookie is gone), but only when the test says so:
  // until then the app must not show what it knew about the session.
  const me = gate()
  server.use(
    http.get('/api/auth/me', async () => {
      await me.opened
      return apiError(401, 'auth.required')
    }),
  )
  await act(() => router.navigate('/hoy'))
  expect(screen.queryByText('Hola, Lupita')).not.toBeInTheDocument()
  expect(screen.queryByText('Zapatería Lupita')).not.toBeInTheDocument()
  expect(screen.queryByRole('navigation', { name: 'Principal' })).not.toBeInTheDocument()
  me.release()
  await expectPath(router, '/ingresar')
  expect(await screen.findByRole('button', { name: 'Ingresar' })).toBeInTheDocument()
  expect(screen.queryByText('Hola, Lupita')).not.toBeInTheDocument()
})
