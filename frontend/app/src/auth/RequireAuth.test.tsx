import { render, screen, waitFor } from '@testing-library/react'
import { http, HttpResponse } from 'msw'
import { MemoryRouter } from 'react-router'
import { expect, test } from 'vitest'
import { HoyPage } from '../pages/HoyPage'
import { apiError, gate, lupita, mockApi, sentTo, server, signIn } from '../test/msw'
import { expectAlert, expectPath, renderAt } from '../test/renderAt'

mockApi()

const mes = () => sentTo('GET', '/api/auth/me')

test('RequireAuth: 401 en /me redirige a /ingresar', async () => {
  const { router } = renderAt('/hoy')
  await expectPath(router, '/ingresar')
  expect(await screen.findByRole('button', { name: 'Ingresar' })).toBeInTheDocument()
  // Replaced, so "back" does not return to the protected page.
  expect(router.state.historyAction).toBe('REPLACE')
  expect(screen.queryByRole('navigation', { name: 'Principal' })).not.toBeInTheDocument()
})

test.each(['/', '/hoy', '/chats', '/chats/123', '/clientes', '/mas', '/no-existe'])(
  'RequireAuth: sin sesión, %s lleva a /ingresar',
  async (path) => {
    const { router } = renderAt(path)
    await expectPath(router, '/ingresar')
  },
)

test('RequireAuth: mientras pregunta por la sesión no muestra la app', async () => {
  const me = gate()
  server.use(
    http.get('/api/auth/me', async () => {
      await me.opened
      return HttpResponse.json(lupita)
    }),
  )
  const { router } = renderAt('/hoy')
  await waitFor(() => expect(mes()).toHaveLength(1))
  expect(screen.queryByRole('navigation', { name: 'Principal' })).not.toBeInTheDocument()
  expect(screen.queryByRole('heading', { name: 'Hoy' })).not.toBeInTheDocument()
  expect(screen.queryByText('Aquí verás a quién contestar y a quién dar seguimiento.')).not.toBeInTheDocument()
  expect(router.state.location.pathname).toBe('/hoy')
  me.release()
  expect(await screen.findByText('Hola, Lupita')).toBeInTheDocument()
})

test('RequireAuth: con sesión muestra la app y Hoy saluda con el nombre y el negocio', async () => {
  signIn()
  const { router } = renderAt('/hoy')
  expect(await screen.findByText('Hola, Lupita')).toBeInTheDocument()
  expect(screen.getByText('Zapatería Lupita')).toBeInTheDocument()
  expect(screen.getByRole('navigation', { name: 'Principal' })).toBeInTheDocument()
  expect(screen.getByRole('heading', { level: 1, name: 'Hoy' })).toBeInTheDocument()
  expect(screen.getByText('Aquí verás a quién contestar y a quién dar seguimiento.')).toBeInTheDocument()
  expect(router.state.location.pathname).toBe('/hoy')
})

test('RequireAuth: con sesión, / lleva a /hoy', async () => {
  signIn()
  const { router } = renderAt('/')
  await expectPath(router, '/hoy')
  expect(await screen.findByText('Hola, Lupita')).toBeInTheDocument()
})

test.each([
  { caso: '500', respuesta: () => apiError(500, 'internal'), mensaje: 'Ocurrió un error inesperado. Intenta de nuevo.' },
  { caso: 'sin red', respuesta: () => HttpResponse.error(), mensaje: 'No hay conexión. Revisa tu internet e intenta de nuevo.' },
])('RequireAuth: con $caso en /me avisa y "Reintentar" vuelve a preguntar', async ({ respuesta, mensaje }) => {
  let falla = true
  server.use(http.get('/api/auth/me', () => (falla ? respuesta() : HttpResponse.json(lupita))))
  const { router, user } = renderAt('/hoy')
  await expectAlert(mensaje)
  // Not a missing session: it stays where it was and shows no app.
  expect(router.state.location.pathname).toBe('/hoy')
  expect(screen.queryByRole('navigation', { name: 'Principal' })).not.toBeInTheDocument()
  const antes = mes().length
  falla = false
  await user.click(screen.getByRole('button', { name: 'Reintentar' }))
  expect(await screen.findByText('Hola, Lupita')).toBeInTheDocument()
  expect(mes().length).toBeGreaterThan(antes)
  expect(router.state.location.pathname).toBe('/hoy')
})

test('Hoy sin sesión no saluda', () => {
  render(
    <MemoryRouter>
      <HoyPage />
    </MemoryRouter>,
  )
  expect(screen.queryByText(/^Hola,/)).not.toBeInTheDocument()
  expect(screen.queryByText('Zapatería Lupita')).not.toBeInTheDocument()
})
