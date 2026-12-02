import { screen } from '@testing-library/react'
import { expect, test } from 'vitest'
import { mockApi, RESET_TOKEN, sentTo } from '../test/msw'
import { expectAlert, expectFieldError, expectPath, renderAt } from '../test/renderAt'

mockApi()

const ENVIADO = 'Si el correo tiene una cuenta, te enviamos un enlace para cambiar tu contraseña.'
const ENLACE_VENCIDO = 'El enlace ya no sirve. Pide uno nuevo.'

const pedidos = () => sentTo('POST', '/api/auth/password-reset/request')
const cambios = () => sentTo('POST', '/api/auth/password-reset/confirm')

test.each(['lupita@example.com', 'nadie@example.com'])(
  'recuperar: con %s pide el enlace y dice lo mismo exista o no la cuenta',
  async (correo) => {
    const { user, router } = renderAt('/recuperar')
    const campo = await screen.findByLabelText('Correo')
    expect(campo).toHaveProperty('type', 'email')
    await user.type(campo, correo)
    await user.click(screen.getByRole('button', { name: 'Enviar enlace' }))
    expect(await screen.findByText(ENVIADO)).toBeInTheDocument()
    expect(router.state.location.pathname).toBe('/recuperar')
    const [pedido] = pedidos()
    expect(pedido?.contentType).toMatch(/^application\/json(;|$)/i)
    expect(JSON.parse((await pedido?.body) ?? '')).toEqual({ email: correo })
  },
)

test('recuperar: sin correo lo pide y no se envía nada', async () => {
  const { user } = renderAt('/recuperar')
  await user.click(await screen.findByRole('button', { name: 'Enviar enlace' }))
  await expectFieldError('Correo', 'Ingresa tu correo')
  expect(screen.queryByText(ENVIADO)).not.toBeInTheDocument()
  expect(pedidos()).toHaveLength(0)
})

test('restablecer: guarda la contraseña nueva y lleva a /ingresar con un aviso', async () => {
  const { user, router } = renderAt(`/restablecer?token=${RESET_TOKEN}`)
  const campo = await screen.findByLabelText('Nueva contraseña')
  expect(campo).toHaveProperty('type', 'password')
  await user.type(campo, 'nueva-clave-2026')
  await user.click(screen.getByRole('button', { name: 'Guardar contraseña' }))
  await expectPath(router, '/ingresar')
  expect(await screen.findByText('Listo. Ingresa con tu nueva contraseña.')).toBeInTheDocument()
  expect(screen.getByRole('button', { name: 'Ingresar' })).toBeInTheDocument()
  const [cambio] = cambios()
  expect(cambio?.contentType).toMatch(/^application\/json(;|$)/i)
  expect(JSON.parse((await cambio?.body) ?? '')).toEqual({ token: RESET_TOKEN, password: 'nueva-clave-2026' })
})

test('restablecer: un enlace vencido dice que pidas otro', async () => {
  const { user, router } = renderAt('/restablecer?token=usado')
  await user.type(await screen.findByLabelText('Nueva contraseña'), 'nueva-clave-2026')
  await user.click(screen.getByRole('button', { name: 'Guardar contraseña' }))
  await expectAlert(ENLACE_VENCIDO)
  expect(router.state.location.pathname).toBe('/restablecer')
  expect(cambios()).toHaveLength(1)
})

test('restablecer: una contraseña de 7 caracteres no se envía', async () => {
  const { user } = renderAt(`/restablecer?token=${RESET_TOKEN}`)
  await user.type(await screen.findByLabelText('Nueva contraseña'), '1234567')
  await user.click(screen.getByRole('button', { name: 'Guardar contraseña' }))
  await expectFieldError('Nueva contraseña', 'La contraseña debe tener al menos 8 caracteres.')
  expect(cambios()).toHaveLength(0)
})

test('restablecer: sin token dice que el enlace no sirve y ofrece pedir otro', async () => {
  renderAt('/restablecer')
  expect(await screen.findByText(ENLACE_VENCIDO)).toBeInTheDocument()
  const enlaces = screen.getAllByRole('link').map((l) => l.getAttribute('href'))
  expect(enlaces).toContain('/recuperar')
  expect(cambios()).toHaveLength(0)
})
