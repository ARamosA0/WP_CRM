import { screen, waitFor } from '@testing-library/react'
import type { UserEvent } from '@testing-library/user-event'
import { http, HttpResponse } from 'msw'
import { expect, test } from 'vitest'
import { apiError, gate, lupita, mockApi, sentTo, server } from '../test/msw'
import { expectAlert, expectFieldError, expectPath, renderAt } from '../test/renderAt'

mockApi()

const VALIDO = {
  negocio: 'Zapatería Lupita',
  giro: 'Zapatería',
  nombre: 'Lupita',
  correo: 'lupita@example.com',
  clave: 'ñandú-2026',
}

type Campos = typeof VALIDO

const VACIOS: Array<{ campo: keyof Campos; label: string; mensaje: string }> = [
  { campo: 'negocio', label: 'Nombre de tu negocio', mensaje: 'Ingresa el nombre de tu negocio' },
  { campo: 'giro', label: 'Giro', mensaje: 'Elige el giro de tu negocio' },
  { campo: 'nombre', label: 'Tu nombre', mensaje: 'Ingresa tu nombre' },
  { campo: 'correo', label: 'Correo', mensaje: 'Ingresa tu correo' },
  { campo: 'clave', label: 'Contraseña', mensaje: 'Ingresa una contraseña' },
]

// fillRegister fills the form; an empty value leaves its field untouched.
async function fillRegister(user: UserEvent, cambios: Partial<Campos> = {}) {
  const v = { ...VALIDO, ...cambios }
  const negocio = await screen.findByLabelText('Nombre de tu negocio')
  if (v.negocio) await user.type(negocio, v.negocio)
  if (v.giro) await user.selectOptions(screen.getByLabelText('Giro'), v.giro)
  if (v.nombre) await user.type(screen.getByLabelText('Tu nombre'), v.nombre)
  if (v.correo) await user.type(screen.getByLabelText('Correo'), v.correo)
  if (v.clave) await user.type(screen.getByLabelText('Contraseña'), v.clave)
}

function submitButton() {
  return screen.getByRole('button', { name: 'Crear cuenta gratis' })
}

async function submit(user: UserEvent) {
  await user.click(submitButton())
}

const signups = () => sentTo('POST', '/api/auth/signup')

test('registro: tiene sus campos, el botón y el enlace para ingresar', async () => {
  renderAt('/registro')
  expect(await screen.findByLabelText('Nombre de tu negocio')).toHaveProperty('type', 'text')
  const giro = screen.getByLabelText('Giro')
  expect(giro).toBeInstanceOf(HTMLSelectElement)
  expect(Array.from((giro as HTMLSelectElement).options, (o) => [o.textContent, o.value])).toEqual([
    ['Elige el giro', ''],
    ['Zapatería', 'zapateria'],
    ['Sastrería', 'sastreria'],
    ['Bodega', 'bodega'],
    ['Tienda', 'tienda'],
    ['Otro', 'otro'],
  ])
  expect(giro).toHaveValue('')
  expect(screen.getByLabelText('Tu nombre')).toHaveProperty('type', 'text')
  expect(screen.getByLabelText('Correo')).toHaveProperty('type', 'email')
  expect(screen.getByLabelText('Contraseña')).toHaveProperty('type', 'password')
  expect(submitButton()).toBeEnabled()
  expect(screen.getByRole('link', { name: 'Ya tengo cuenta' })).toHaveAttribute('href', '/ingresar')
  // Public: no session needed, so no app navigation.
  expect(screen.queryByRole('navigation', { name: 'Principal' })).not.toBeInTheDocument()
})

test('registro: valida vacíos en el cliente', async () => {
  const { user } = renderAt('/registro')
  await user.click(await screen.findByRole('button', { name: 'Crear cuenta gratis' }))
  expect(await screen.findByText('Ingresa el nombre de tu negocio')).toBeInTheDocument()
})

test('registro: sin datos, cada campo dice qué le falta y no se envía nada', async () => {
  const { user } = renderAt('/registro')
  await user.click(await screen.findByRole('button', { name: 'Crear cuenta gratis' }))
  for (const { label, mensaje } of VACIOS) await expectFieldError(label, mensaje)
  expect(signups()).toHaveLength(0)
})

test.each(VACIOS)('registro: sin "$label" solo ese campo pide su dato', async ({ campo, label, mensaje }) => {
  const { user } = renderAt('/registro')
  await fillRegister(user, { [campo]: '' })
  await submit(user)
  await expectFieldError(label, mensaje)
  for (const otro of VACIOS.filter((v) => v.campo !== campo)) {
    expect(screen.queryByText(otro.mensaje)).not.toBeInTheDocument()
  }
  expect(signups()).toHaveLength(0)
})

test.each([
  { campo: 'negocio', label: 'Nombre de tu negocio', mensaje: 'Ingresa el nombre de tu negocio' },
  { campo: 'nombre', label: 'Tu nombre', mensaje: 'Ingresa tu nombre' },
] as const)('registro: "$label" con solo espacios cuenta como vacío', async ({ campo, label, mensaje }) => {
  const { user } = renderAt('/registro')
  await fillRegister(user, { [campo]: '   ' })
  await submit(user)
  await expectFieldError(label, mensaje)
  expect(signups()).toHaveLength(0)
})

test('registro: una contraseña de 7 caracteres no se envía', async () => {
  const { user } = renderAt('/registro')
  await fillRegister(user, { clave: '1234567' })
  await submit(user)
  await expectFieldError('Contraseña', 'La contraseña debe tener al menos 8 caracteres.')
  expect(signups()).toHaveLength(0)
})

test('registro: una contraseña de 8 caracteres sí se envía', async () => {
  const { user, router } = renderAt('/registro')
  await fillRegister(user, { clave: '12345678' })
  await submit(user)
  await expectPath(router, '/hoy')
  expect(signups()).toHaveLength(1)
  expect(screen.queryByText('La contraseña debe tener al menos 8 caracteres.')).not.toBeInTheDocument()
})

test('registro: manda al API los datos del formulario y nada más', async () => {
  const { user, router } = renderAt('/registro')
  await fillRegister(user)
  await submit(user)
  await expectPath(router, '/hoy')
  const [signup] = signups()
  expect(signup?.contentType).toMatch(/^application\/json(;|$)/i)
  expect(JSON.parse((await signup?.body) ?? '')).toEqual({
    business_name: 'Zapatería Lupita',
    business_type: 'zapateria',
    owner_name: 'Lupita',
    email: 'lupita@example.com',
    password: 'ñandú-2026',
  })
})

test('registro: muestra el mensaje del código 409', async () => {
  server.use(http.post('/api/auth/signup', () => HttpResponse.json({ error: { code: 'auth.email_taken', message: 'x' } }, { status: 409 })))
  const { user } = renderAt('/registro')
  await fillRegister(user)
  await submit(user)
  expect(await screen.findByText('Ya existe una cuenta con ese correo.')).toBeInTheDocument()
  await expectAlert('Ya existe una cuenta con ese correo.')
})

test('registro: tras un error se puede corregir y volver a enviar', async () => {
  server.use(http.post('/api/auth/signup', () => apiError(409, 'auth.email_taken'), { once: true }))
  const { user, router } = renderAt('/registro')
  await fillRegister(user)
  await submit(user)
  await expectAlert('Ya existe una cuenta con ese correo.')
  await waitFor(() => expect(submitButton()).toBeEnabled())
  await user.clear(screen.getByLabelText('Correo'))
  await user.type(screen.getByLabelText('Correo'), 'lupita2@example.com')
  await submit(user)
  await expectPath(router, '/hoy')
  expect(signups()).toHaveLength(2)
})

test.each([
  { caso: '400 user.email_invalid', respuesta: () => apiError(400, 'user.email_invalid'), mensaje: 'Revisa tu correo.' },
  { caso: '400 user.name_invalid', respuesta: () => apiError(400, 'user.name_invalid'), mensaje: 'Revisa tu nombre.' },
  {
    caso: '400 organization.name_invalid',
    respuesta: () => apiError(400, 'organization.name_invalid'),
    mensaje: 'El nombre del negocio debe tener entre 2 y 80 caracteres.',
  },
  {
    caso: '400 auth.password_too_long',
    respuesta: () => apiError(400, 'auth.password_too_long'),
    mensaje: 'La contraseña puede tener como máximo 128 caracteres.',
  },
  { caso: '400 request.too_large', respuesta: () => apiError(400, 'request.too_large'), mensaje: 'Los datos son demasiado largos.' },
  {
    caso: 'un código sin mensaje propio',
    respuesta: () => apiError(400, 'organization.business_type_invalid'),
    mensaje: 'Ocurrió un error inesperado. Intenta de nuevo.',
  },
  { caso: '500 internal', respuesta: () => apiError(500, 'internal'), mensaje: 'Ocurrió un error inesperado. Intenta de nuevo.' },
  {
    caso: 'sin red',
    respuesta: () => HttpResponse.error(),
    mensaje: 'No hay conexión. Revisa tu internet e intenta de nuevo.',
  },
])('registro: $caso muestra "$mensaje"', async ({ respuesta, mensaje }) => {
  server.use(http.post('/api/auth/signup', respuesta))
  const { user, router } = renderAt('/registro')
  await fillRegister(user)
  await submit(user)
  await expectAlert(mensaje)
  expect(router.state.location.pathname).toBe('/registro')
  await waitFor(() => expect(submitButton()).toBeEnabled())
})

test('registro: doble clic en "Crear cuenta gratis" manda una sola petición', async () => {
  const respuesta = gate()
  server.use(
    http.post('/api/auth/signup', async () => {
      await respuesta.opened
      return HttpResponse.json(lupita, { status: 201 })
    }),
  )
  const { user, router } = renderAt('/registro')
  await fillRegister(user)
  const boton = submitButton()
  await user.dblClick(boton)
  await waitFor(() => expect(signups()).toHaveLength(1))
  // While the request is in flight the button cannot send it again.
  await waitFor(() => expect(boton).toBeDisabled())
  await user.click(boton)
  respuesta.release()
  await expectPath(router, '/hoy')
  expect(signups()).toHaveLength(1)
})

test('registro exitoso lleva a /hoy', async () => {
  // /me does not answer: Hoy must show the profile the sign-up returned.
  const me = gate()
  server.use(
    http.get('/api/auth/me', async () => {
      await me.opened
      return HttpResponse.json(lupita)
    }),
  )
  const { user, router } = renderAt('/registro')
  await fillRegister(user, { negocio: 'Sastrería Don Pepe', giro: 'Sastrería', nombre: 'Pepe', correo: 'pepe@example.com' })
  await submit(user)
  await expectPath(router, '/hoy')
  expect(await screen.findByText('Hola, Pepe')).toBeInTheDocument()
  expect(screen.getByText('Sastrería Don Pepe')).toBeInTheDocument()
  expect(screen.getByRole('navigation', { name: 'Principal' })).toBeInTheDocument()
  me.release()
})
