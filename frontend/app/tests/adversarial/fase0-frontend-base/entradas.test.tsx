// Adversarial: emojis and odd text in the forms, and submits that arrive
// twice at the same moment.
import { fireEvent, screen, waitFor } from '@testing-library/react'
import type { UserEvent } from '@testing-library/user-event'
import { http, HttpResponse } from 'msw'
import { expect, test } from 'vitest'
import { gate, LUPITA, lupita, mockApi, sentTo, server } from '../../../src/test/msw'
import { expectPath, renderAt } from '../../../src/test/renderAt'

mockApi()

type Datos = { negocio: string; nombre: string; correo: string; clave: string }
const VALIDO: Datos = { negocio: 'Zapatería Lupita', nombre: 'Lupita', correo: 'lupita@example.com', clave: 'ñandú-2026' }

// llenar pastes each value, as a user who copies a name from WhatsApp.
async function llenar(user: UserEvent, cambios: Partial<Datos> = {}) {
  const d = { ...VALIDO, ...cambios }
  const pegar = async (label: string, valor: string) => {
    await user.click(screen.getByLabelText(label))
    await user.paste(valor)
  }
  await screen.findByLabelText('Nombre de tu negocio')
  await pegar('Nombre de tu negocio', d.negocio)
  await user.selectOptions(screen.getByLabelText('Giro'), 'Zapatería')
  await pegar('Tu nombre', d.nombre)
  await pegar('Correo', d.correo)
  await pegar('Contraseña', d.clave)
}

const boton = () => screen.getByRole('button', { name: 'Crear cuenta gratis' })
const signups = () => sentTo('POST', '/api/auth/signup')

async function cuerpoDelRegistro(): Promise<Record<string, string>> {
  const [s] = signups()
  return JSON.parse((await s?.body) ?? '{}') as Record<string, string>
}

// 80 emojis of every shape: plain, with skin tone, flags, families joined
// with ZWJ, keycaps and with variation selectors.
const EMOJIS = ['🏪', '👍🏽', '🇵🇪', '👨‍👩‍👧‍👦', '1️⃣', '❤️', '🧵', '👩🏾‍🔧']
const OCHENTA = Array.from({ length: 80 }, (_, i) => EMOJIS[i % EMOJIS.length]).join('')

test('80 emojis de toda clase en el negocio y el nombre llegan intactos al API y Hoy los muestra tal cual', async () => {
  const nombre = '👩🏾‍🔧'.repeat(40) + '🇵🇪'.repeat(40)
  const { user, router } = renderAt('/registro')
  await llenar(user, { negocio: OCHENTA, nombre })
  await user.click(boton())
  await expectPath(router, '/hoy')
  const body = await cuerpoDelRegistro()
  expect(body.business_name).toBe(OCHENTA)
  expect(body.owner_name).toBe(nombre)
  expect(await screen.findByText(`Hola, ${nombre}`)).toBeInTheDocument()
  expect(screen.getByText(OCHENTA)).toBeInTheDocument()
})

test('un nombre que parece HTML se muestra como texto y no crea elementos', async () => {
  const negocio = '<img src=x onerror="window.__xss=1"> & {{7*7}}'
  const nombre = '<script>window.__xss=2</script>'
  const { user, router } = renderAt('/registro')
  await llenar(user, { negocio, nombre })
  await user.click(boton())
  await expectPath(router, '/hoy')
  expect(await screen.findByText(`Hola, ${nombre}`)).toBeInTheDocument()
  expect(screen.getByText(negocio)).toBeInTheDocument()
  expect(document.querySelector('main img, main script')).toBeNull()
  expect((window as unknown as { __xss?: number }).__xss).toBeUndefined()
})

test('contraseña: 7 emojis no se envían aunque ocupen 14 unidades UTF-16; 8 emojis sí', async () => {
  const { user, router } = renderAt('/registro')
  await llenar(user, { clave: '🔑'.repeat(7) })
  await user.click(boton())
  expect(await screen.findByText('La contraseña debe tener al menos 8 caracteres.')).toBeInTheDocument()
  expect(signups()).toHaveLength(0)

  await user.click(screen.getByLabelText('Contraseña'))
  await user.paste('🔒')
  await user.click(boton())
  await expectPath(router, '/hoy')
  expect((await cuerpoDelRegistro()).password).toBe('🔑'.repeat(7) + '🔒')
})

test('contraseña con tildes combinadas (4 letras, 8 puntos de código) se cuenta como el API y se envía sin normalizar', async () => {
  const clave = 'áéíó' // "áéíó" in NFD
  const { user, router } = renderAt('/registro')
  await llenar(user, { clave })
  await user.click(boton())
  await expectPath(router, '/hoy')
  expect((await cuerpoDelRegistro()).password).toBe(clave)
})

test('Enter dos veces seguidas en la contraseña manda un solo registro', async () => {
  const respuesta = gate()
  server.use(
    http.post('/api/auth/signup', async () => {
      await respuesta.opened
      return HttpResponse.json(lupita, { status: 201 })
    }),
  )
  const { user, router } = renderAt('/registro')
  await llenar(user)
  await user.type(screen.getByLabelText('Contraseña'), '{Enter}{Enter}')
  await waitFor(() => expect(signups()).toHaveLength(1))
  respuesta.release()
  await expectPath(router, '/hoy')
  expect(signups()).toHaveLength(1)
})

test('dos envíos del registro en el mismo instante mandan una sola petición', async () => {
  const { user, router } = renderAt('/registro')
  await llenar(user)
  const form = boton().closest('form')!
  fireEvent.submit(form)
  fireEvent.submit(form)
  fireEvent.submit(form)
  await expectPath(router, '/hoy')
  expect(signups()).toHaveLength(1)
})

test('dos envíos del ingreso en el mismo instante mandan una sola petición', async () => {
  const { user, router } = renderAt('/ingresar')
  await user.type(await screen.findByLabelText('Correo'), LUPITA.email)
  await user.type(screen.getByLabelText('Contraseña'), LUPITA.password)
  const form = screen.getByRole('button', { name: 'Ingresar' }).closest('form')!
  fireEvent.submit(form)
  fireEvent.submit(form)
  await expectPath(router, '/hoy')
  expect(sentTo('POST', '/api/auth/login')).toHaveLength(1)
})
