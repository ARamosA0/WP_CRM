// Adversarial: no network. The service worker of the PWA stays on, as on the
// phone of a user who installed the app.
import { expect, test, type Page } from '@playwright/test'
import { CLAVE, correoNuevo, crearCuentaPorApi, esperarPantalla, llenarRegistro } from './helpers'

const SIN_RED = 'No hay conexión. Revisa tu internet e intenta de nuevo.'
const unaVez = () => test.skip(test.info().project.name !== 'celular', 'no depende del tamaño')

// controladaPorElServiceWorker waits until the PWA's service worker is
// active and in charge of the page, as after a first visit.
async function controladaPorElServiceWorker(page: Page) {
  await page.evaluate(() => navigator.serviceWorker.ready.then(() => undefined))
  if (!(await page.evaluate(() => navigator.serviceWorker.controller !== null))) await page.reload()
  await expect.poll(() => page.evaluate(() => navigator.serviceWorker.controller !== null)).toBe(true)
}

// Requirement of these three: the app's own answer to a request that cannot
// reach the API (src/api/client.ts: ApiError "network"; messages.ts:
// "No hay conexión. Revisa tu internet e intenta de nuevo."), the attack
// "sin red al enviar el formulario" of Task 20 and the identity's voice:
// "Los errores dicen qué pasó y qué hacer". context.setOffline() turns the
// browser offline as a phone without signal does (navigator.onLine false and
// the "offline" event), not only a failed request.
test('sin red al crear la cuenta: avisa, conserva lo escrito y, con red, crea una sola cuenta', async ({ page, context }, info) => {
  unaVez()
  const respuestas: number[] = []
  context.on('response', (r) => {
    if (r.request().method() === 'POST' && new URL(r.url()).pathname === '/api/auth/signup') respuestas.push(r.status())
  })
  await page.goto('/registro')
  await esperarPantalla(page)
  await controladaPorElServiceWorker(page)
  const cuenta = { negocio: 'Bodega Sin Señal', nombre: 'Lucho', correo: correoNuevo(info, 'offline'), clave: CLAVE }
  await llenarRegistro(page, cuenta)

  await context.setOffline(true)
  const boton = page.getByRole('button', { name: 'Crear cuenta gratis' })
  await boton.click()
  await expect(page.getByRole('alert')).toHaveText(SIN_RED)
  await expect(page).toHaveURL(/\/registro$/)
  await expect(boton).toBeEnabled()
  await expect(page.getByLabel('Nombre de tu negocio')).toHaveValue(cuenta.negocio)
  await expect(page.getByLabel('Giro')).toHaveValue('zapateria')
  await expect(page.getByLabel('Tu nombre')).toHaveValue(cuenta.nombre)
  await expect(page.getByLabel('Correo')).toHaveValue(cuenta.correo)
  await expect(page.getByLabel('Contraseña')).toHaveValue(cuenta.clave)
  // A second try while still offline says the same, and sends nothing.
  await boton.click()
  await expect(page.getByRole('alert')).toHaveText(SIN_RED)

  await context.setOffline(false)
  await boton.click()
  await expect(page).toHaveURL(/\/hoy$/)
  await expect(page.getByText('Hola, Lucho', { exact: true })).toBeVisible()
  expect(respuestas, 'respuestas del API al registro').toEqual([201])
})

test('sin red al ingresar: avisa y se queda en /ingresar; con red, entra', async ({ page, context }, info) => {
  unaVez()
  const c = await crearCuentaPorApi(page, info)
  await context.clearCookies()
  await page.goto('/ingresar')
  await controladaPorElServiceWorker(page)
  await page.getByLabel('Correo').fill(c.correo)
  await page.getByLabel('Contraseña').fill(c.clave)
  await context.setOffline(true)
  await page.getByRole('button', { name: 'Ingresar', exact: true }).click()
  await expect(page.getByRole('alert')).toHaveText(SIN_RED)
  await expect(page).toHaveURL(/\/ingresar$/)
  await context.setOffline(false)
  await page.getByRole('button', { name: 'Ingresar', exact: true }).click()
  await expect(page).toHaveURL(/\/hoy$/)
})

test('sin red al cerrar sesión: avisa y sigue en Más; con red, sale', async ({ page, context }, info) => {
  unaVez()
  await crearCuentaPorApi(page, info)
  await page.goto('/mas')
  await controladaPorElServiceWorker(page)
  await context.setOffline(true)
  await page.getByRole('button', { name: 'Cerrar sesión' }).click()
  await expect(page.getByRole('alert')).toHaveText(SIN_RED)
  await expect(page).toHaveURL(/\/mas$/)
  await context.setOffline(false)
  await page.getByRole('button', { name: 'Cerrar sesión' }).click()
  await expect(page).toHaveURL(/\/ingresar$/)
})

test('sin red, la app instalada abre, dice que no hay conexión y "Reintentar" entra cuando vuelve la red', async ({ page, context }, info) => {
  unaVez()
  await crearCuentaPorApi(page, info, { nombre: 'Lupe' })
  await page.goto('/hoy')
  await controladaPorElServiceWorker(page)
  await context.setOffline(true)
  await page.reload()
  await expect(page.getByRole('alert')).toHaveText(SIN_RED)
  await expect(page.getByText('Hola, Lupe')).toHaveCount(0)
  await context.setOffline(false)
  await page.getByRole('button', { name: 'Reintentar' }).click()
  await expect(page.getByText('Hola, Lupe', { exact: true })).toBeVisible()
})

test('sin red, la app sigue con su tipografía (Atkinson Hyperlegible Next y Bungee)', async ({ page, context }) => {
  // docs/design/identidad-visual.md, Tipografía: "Se sirve desde la app
  // (@fontsource-variable), así que funciona sin conexión."
  unaVez()
  await page.goto('/ingresar')
  await esperarPantalla(page)
  await controladaPorElServiceWorker(page)
  await context.setOffline(true)
  await page.reload()
  await esperarPantalla(page)
  const caras = await page.evaluate(async () => {
    await document.fonts.ready
    return [...document.fonts].filter((f) => f.status !== 'unloaded').map((f) => `${f.family}: ${f.status}`)
  })
  await context.setOffline(false)
  expect(caras.some((c) => c.startsWith('Atkinson')), `caras usadas: ${caras.join(', ')}`).toBe(true)
  expect(caras.some((c) => c.startsWith('Bungee')), `caras usadas: ${caras.join(', ')}`).toBe(true)
  expect(caras.filter((c) => !c.endsWith(': loaded')), 'caras que no cargaron sin red').toEqual([])
})
