import { screen, waitFor } from '@testing-library/react'
import type { UserEvent } from '@testing-library/user-event'
import { http, HttpResponse } from 'msw'
import { expect, test } from 'vitest'
import { apiError, gate, LUPITA, lupita, mockApi, sentTo, server } from '../test/msw'
import { expectAlert, expectFieldError, expectPath, renderAt } from '../test/renderAt'

mockApi()

async function fillLogin(user: UserEvent, correo = LUPITA.email, clave = LUPITA.password) {
  const campoCorreo = await screen.findByLabelText('Correo')
  if (correo) await user.type(campoCorreo, correo)
  if (clave) await user.type(screen.getByLabelText('Contraseña'), clave)
}

function submitButton() {
  return screen.getByRole('button', { name: 'Ingresar' })
}

async function submit(user: UserEvent) {
  await user.click(submitButton())
}

const logins = () => sentTo('POST', '/api/auth/login')

test('ingreso: tiene sus campos, el botón y los enlaces', async () => {
  renderAt('/ingresar')
  expect(await screen.findByLabelText('Correo')).toHaveProperty('type', 'email')
  expect(screen.getByLabelText('Contraseña')).toHaveProperty('type', 'password')
  expect(submitButton()).toBeEnabled()
  expect(screen.getByRole('link', { name: 'Crear cuenta gratis' })).toHaveAttribute('href', '/registro')
  expect(screen.getByRole('link', { name: 'Olvidé mi contraseña' })).toHaveAttribute('href', '/recuperar')
  expect(screen.queryByRole('navigation', { name: 'Principal' })).not.toBeInTheDocument()
})

test('ingreso: sin datos, cada campo dice qué le falta y no se envía nada', async () => {
  const { user } = renderAt('/ingresar')
  await user.click(await screen.findByRole('button', { name: 'Ingresar' }))
  await expectFieldError('Correo', 'Ingresa tu correo')
  await expectFieldError('Contraseña', 'Ingresa tu contraseña')
  expect(logins()).toHaveLength(0)
})

test.each([
  { falta: 'Correo', correo: '', clave: LUPITA.password, mensaje: 'Ingresa tu correo', otro: 'Ingresa tu contraseña' },
  { falta: 'Contraseña', correo: LUPITA.email, clave: '', mensaje: 'Ingresa tu contraseña', otro: 'Ingresa tu correo' },
])('ingreso: sin "$falta" solo ese campo pide su dato', async ({ falta, correo, clave, mensaje, otro }) => {
  const { user } = renderAt('/ingresar')
  await fillLogin(user, correo, clave)
  await submit(user)
  await expectFieldError(falta, mensaje)
  expect(screen.queryByText(otro)).not.toBeInTheDocument()
  expect(logins()).toHaveLength(0)
})

test('ingreso: manda al API el correo y la contraseña y nada más', async () => {
  const { user, router } = renderAt('/ingresar')
  await fillLogin(user)
  await submit(user)
  await expectPath(router, '/hoy')
  const [login] = logins()
  expect(login?.contentType).toMatch(/^application\/json(;|$)/i)
  expect(JSON.parse((await login?.body) ?? '')).toEqual({ email: LUPITA.email, password: LUPITA.password })
})

test.each([
  { caso: '401', respuesta: () => apiError(401, 'auth.invalid_credentials'), mensaje: 'Correo o contraseña incorrectos.' },
  {
    caso: '429',
    respuesta: () => apiError(429, 'auth.too_many_attempts'),
    mensaje: 'Demasiados intentos. Espera 15 minutos e intenta de nuevo.',
  },
  { caso: 'sin red', respuesta: () => HttpResponse.error(), mensaje: 'No hay conexión. Revisa tu internet e intenta de nuevo.' },
])('ingreso: $caso muestra "$mensaje"', async ({ respuesta, mensaje }) => {
  server.use(http.post('/api/auth/login', respuesta))
  const { user, router } = renderAt('/ingresar')
  await fillLogin(user)
  await submit(user)
  await expectAlert(mensaje)
  expect(router.state.location.pathname).toBe('/ingresar')
  await waitFor(() => expect(submitButton()).toBeEnabled())
})

test('ingreso: doble clic en "Ingresar" manda una sola petición', async () => {
  const respuesta = gate()
  server.use(
    http.post('/api/auth/login', async () => {
      await respuesta.opened
      return HttpResponse.json(lupita)
    }),
  )
  const { user, router } = renderAt('/ingresar')
  await fillLogin(user)
  const boton = submitButton()
  await user.dblClick(boton)
  await waitFor(() => expect(logins()).toHaveLength(1))
  await waitFor(() => expect(boton).toBeDisabled())
  await user.click(boton)
  respuesta.release()
  await expectPath(router, '/hoy')
  expect(logins()).toHaveLength(1)
})

test('ingreso exitoso lleva a /hoy y saluda', async () => {
  // /me does not answer: Hoy must show the profile the login returned.
  const me = gate()
  server.use(
    http.get('/api/auth/me', async () => {
      await me.opened
      return HttpResponse.json(lupita)
    }),
  )
  const { user, router } = renderAt('/ingresar')
  await fillLogin(user)
  await submit(user)
  await expectPath(router, '/hoy')
  expect(await screen.findByText('Hola, Lupita')).toBeInTheDocument()
  expect(screen.getByText('Zapatería Lupita')).toBeInTheDocument()
  me.release()
})
