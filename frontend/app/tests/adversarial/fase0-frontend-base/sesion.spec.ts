// Adversarial: duplicates, sessions and odd input against the real API.
import { expect, test } from '@playwright/test'
import { CLAVE, contarPeticiones, correoNuevo, crearCuentaPorApi, esperarPantalla, llenarRegistro } from './helpers'

// The service worker never answers /api, but it would sit between the page
// and page.route()/request events; without it the counts are exact.
test.use({ serviceWorkers: 'block' })

const unaVez = () => test.skip(test.info().project.name !== 'celular', 'no depende del tamaño')

test('doble clic en "Crear cuenta gratis" crea una sola cuenta y entra a Hoy sin aviso de correo repetido', async ({ page }, info) => {
  const signups = contarPeticiones(page, 'POST', '/api/auth/signup')
  await page.goto('/registro')
  await llenarRegistro(page, { negocio: 'Zapatería Lupita', nombre: 'Lupita', correo: correoNuevo(info, 'dblclick'), clave: CLAVE })
  await page.getByRole('button', { name: 'Crear cuenta gratis' }).dblclick()
  await expect(page).toHaveURL(/\/hoy$/)
  await expect(page.getByText('Hola, Lupita', { exact: true })).toBeVisible()
  await expect(page.getByText('Ya existe una cuenta con ese correo.')).toHaveCount(0)
  expect(signups).toHaveLength(1)
})

test('tres clics en el mismo instante en "Crear cuenta gratis" e "Ingresar" mandan una sola petición cada uno', async ({ page }, info) => {
  const signups = contarPeticiones(page, 'POST', '/api/auth/signup')
  const logins = contarPeticiones(page, 'POST', '/api/auth/login')
  const correo = correoNuevo(info, 'triple')
  await page.goto('/registro')
  await llenarRegistro(page, { negocio: 'Zapatería Lupita', nombre: 'Lupita', correo, clave: CLAVE })
  // Three clicks in one task: no re-render can disable the button between them.
  const tresClics = (texto: string) =>
    page.evaluate((t) => {
      const b = [...document.querySelectorAll('button')].find((x) => x.textContent === t)!
      b.click()
      b.click()
      b.click()
    }, texto)
  await tresClics('Crear cuenta gratis')
  await expect(page).toHaveURL(/\/hoy$/)
  expect(signups).toHaveLength(1)

  await page.context().clearCookies()
  await page.goto('/ingresar')
  await page.getByLabel('Correo').fill(correo)
  await page.getByLabel('Contraseña').fill(CLAVE)
  await tresClics('Ingresar')
  await expect(page).toHaveURL(/\/hoy$/)
  expect(logins).toHaveLength(1)
})

test('el mismo correo en dos pestañas a la vez: una entra a Hoy y la otra dice que el correo ya existe', async ({ context }, info) => {
  unaVez()
  const correo = correoNuevo(info, 'pestanas')
  const [a, b] = [await context.newPage(), await context.newPage()]
  for (const p of [a, b]) {
    await p.goto('/registro')
    await llenarRegistro(p, { negocio: 'Bodega Doña Rosa', nombre: 'Rosa', correo, clave: CLAVE })
  }
  await Promise.all([a, b].map((p) => p.getByRole('button', { name: 'Crear cuenta gratis' }).click()))
  const repetido = 'Ya existe una cuenta con ese correo.'
  const destino = async (p: typeof a) => {
    await expect(p.getByText(repetido).or(p.getByText('Hola, Rosa', { exact: true }))).toBeVisible()
    return p.url().endsWith('/hoy') ? 'hoy' : await p.getByRole('alert').innerText()
  }
  expect((await Promise.all([destino(a), destino(b)])).sort()).toEqual([repetido, 'hoy'])
})

test('volver atrás y adelante tras cerrar sesión no muestra nada del negocio', async ({ page }, info) => {
  const c = await crearCuentaPorApi(page, info, { negocio: 'Sastrería Reservada', nombre: 'Rosaura' })
  await page.goto('/hoy')
  await expect(page.getByText(`Hola, ${c.nombre}`, { exact: true })).toBeVisible()
  await page.getByRole('navigation', { name: 'Principal' }).getByRole('link', { name: 'Más' }).click()
  await page.getByRole('button', { name: 'Cerrar sesión' }).click()
  await expect(page).toHaveURL(/\/ingresar$/)
  expect((await page.context().cookies()).map((k) => k.name)).not.toContain('wacrm_session')

  // From now on, any frame that shows the name or the business is a leak.
  // /me answers late, so a screen drawn from memory would have time to show.
  await page.evaluate(
    ({ nombre, negocio }) => {
      const w = window as unknown as { __fuga: string[] }
      w.__fuga = []
      new MutationObserver(() => {
        const t = document.body.innerText
        if (t.includes(nombre) || t.includes(negocio)) w.__fuga.push(location.pathname)
      }).observe(document.body, { childList: true, subtree: true, characterData: true })
    },
    { nombre: c.nombre, negocio: c.negocio },
  )
  await page.route('**/api/auth/me', async (route) => {
    await new Promise((r) => setTimeout(r, 400))
    await route.continue()
  })

  await page.goBack()
  await expect(page).toHaveURL(/\/ingresar$/)
  await expect(page.getByRole('heading', { name: 'Ingresa a tu negocio' })).toBeVisible()
  await page.goForward().catch(() => undefined)
  await page.goBack().catch(() => undefined)
  await expect(page).toHaveURL(/\/(ingresar|registro)$/)
  await esperarPantalla(page)
  expect(await page.evaluate(() => (window as unknown as { __fuga: string[] }).__fuga)).toEqual([])
  await expect(page.getByRole('navigation', { name: 'Principal' })).toHaveCount(0)
})

test('la cookie de sesión es HttpOnly y SameSite=Lax, el JavaScript de la página no la ve y se borra al salir', async ({ page }, info) => {
  unaVez()
  await page.goto('/registro')
  await llenarRegistro(page, { negocio: 'Zapatería Lupita', nombre: 'Lupita', correo: correoNuevo(info, 'cookie'), clave: CLAVE })
  await page.getByRole('button', { name: 'Crear cuenta gratis' }).click()
  await expect(page).toHaveURL(/\/hoy$/)
  const cookie = (await page.context().cookies()).find((k) => k.name === 'wacrm_session')
  expect(cookie, 'cookie wacrm_session').toBeDefined()
  expect(cookie).toMatchObject({ httpOnly: true, sameSite: 'Lax', path: '/' })
  expect(await page.evaluate(() => document.cookie)).not.toContain('wacrm_session')

  await page.goto('/mas')
  await page.getByRole('button', { name: 'Cerrar sesión' }).click()
  await expect(page).toHaveURL(/\/ingresar$/)
  expect((await page.context().cookies()).find((k) => k.name === 'wacrm_session')).toBeUndefined()
})

test('cerrar sesión en otra pestaña: esta, al recargar, va a /ingresar y no muestra el negocio', async ({ context, page }, info) => {
  unaVez()
  const c = await crearCuentaPorApi(page, info, { negocio: 'Bodega La Otra Pestaña' })
  await page.goto('/hoy')
  await expect(page.getByText(c.negocio, { exact: true })).toBeVisible()
  const otra = await context.newPage()
  await otra.goto('/mas')
  await otra.getByRole('button', { name: 'Cerrar sesión' }).click()
  await expect(otra).toHaveURL(/\/ingresar$/)

  await page.reload()
  await expect(page).toHaveURL(/\/ingresar$/)
  await expect(page.getByText(c.negocio, { exact: true })).toHaveCount(0)
})

test('una contraseña con emojis, ñ y una bandera sirve para registrarse, salir y volver a entrar', async ({ page }, info) => {
  unaVez()
  const clave = '🔑🔒ñandú🇵🇪' // 9 code points, 13 UTF-16 units
  const correo = correoNuevo(info, 'clave-emoji')
  await page.goto('/registro')
  await llenarRegistro(page, { negocio: 'Zapatería Lupita', nombre: 'Lupita', correo, clave })
  await page.getByRole('button', { name: 'Crear cuenta gratis' }).click()
  await expect(page).toHaveURL(/\/hoy$/)
  await page.goto('/mas')
  await page.getByRole('button', { name: 'Cerrar sesión' }).click()
  await expect(page).toHaveURL(/\/ingresar$/)
  await page.getByLabel('Correo').fill(correo)
  await page.getByLabel('Contraseña').fill(clave)
  await page.getByRole('button', { name: 'Ingresar', exact: true }).click()
  await expect(page).toHaveURL(/\/hoy$/)
})

test('81 emojis en el negocio: la app dice "entre 2 y 80 caracteres" y no entra', async ({ page }, info) => {
  unaVez()
  await page.goto('/registro')
  await llenarRegistro(page, { negocio: '🏪'.repeat(81), nombre: 'Lupita', correo: correoNuevo(info, 'emojis81'), clave: CLAVE })
  await page.getByRole('button', { name: 'Crear cuenta gratis' }).click()
  await expect(page.getByRole('alert')).toHaveText('El nombre del negocio debe tener entre 2 y 80 caracteres.')
  await expect(page).toHaveURL(/\/registro$/)
  await expect(page.getByRole('button', { name: 'Crear cuenta gratis' })).toBeEnabled()
})

test('una contraseña pegada de más de 1 MB: la app dice que los datos son demasiado largos', async ({ page }, info) => {
  unaVez()
  await page.goto('/registro')
  await llenarRegistro(page, {
    negocio: 'Zapatería Lupita',
    nombre: 'Lupita',
    correo: correoNuevo(info, 'mega'),
    clave: 'ñ'.repeat(600_000),
  })
  await page.getByRole('button', { name: 'Crear cuenta gratis' }).click()
  await expect(page.getByRole('alert')).toHaveText('Los datos son demasiado largos.')
  await expect(page).toHaveURL(/\/registro$/)
})
