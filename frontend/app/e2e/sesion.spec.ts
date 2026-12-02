import { expect, test, type Page, type TestInfo } from '@playwright/test'

const CLAVE = 'ñandú-2026'

// A new account per run, project and test, so runs never collide.
function correoNuevo(info: TestInfo, caso: string): string {
  return `e2e+${Date.now()}-${caso}-${info.project.name}@example.com`
}

async function registrar(page: Page, correo: string) {
  await page.goto('/registro')
  await page.getByLabel('Nombre de tu negocio').fill('Zapatería Lupita')
  await page.getByLabel('Giro').selectOption({ label: 'Zapatería' })
  await page.getByLabel('Tu nombre').fill('Lupita')
  await page.getByLabel('Correo').fill(correo)
  await page.getByLabel('Contraseña').fill(CLAVE)
  await page.getByRole('button', { name: 'Crear cuenta gratis' }).click()
  await expect(page).toHaveURL(/\/hoy$/)
  await expect(page.getByText('Hola, Lupita', { exact: true })).toBeVisible()
}

test('cerrar sesión protege Hoy y volver a ingresar funciona', async ({ page }, info) => {
  const correo = correoNuevo(info, 'sesion')
  await registrar(page, correo)

  await page.getByRole('navigation', { name: 'Principal' }).getByRole('link', { name: 'Más' }).click()
  await expect(page).toHaveURL(/\/mas$/)
  await page.getByRole('button', { name: 'Cerrar sesión' }).click()
  await expect(page).toHaveURL(/\/ingresar$/)

  // A fresh load of Hoy asks the API, which no longer knows the session.
  await page.goto('/hoy')
  await expect(page).toHaveURL(/\/ingresar$/)
  await expect(page.getByRole('heading', { name: 'Ingresa a tu negocio' })).toBeVisible()

  // The email is the same account however it is written.
  await page.getByLabel('Correo').fill(`  ${correo.toUpperCase()}  `)
  await page.getByLabel('Contraseña').fill(CLAVE)
  await page.getByRole('button', { name: 'Ingresar', exact: true }).click()
  await expect(page).toHaveURL(/\/hoy$/)
  await expect(page.getByText('Hola, Lupita', { exact: true })).toBeVisible()
})

test('una contraseña equivocada no deja ingresar', async ({ page }, info) => {
  const correo = correoNuevo(info, 'clave')
  await registrar(page, correo)
  await page.context().clearCookies()

  await page.goto('/ingresar')
  await page.getByLabel('Correo').fill(correo)
  await page.getByLabel('Contraseña').fill('ñandú-2027')
  await page.getByRole('button', { name: 'Ingresar', exact: true }).click()

  await expect(page.getByRole('alert')).toHaveText('Correo o contraseña incorrectos.')
  await expect(page).toHaveURL(/\/ingresar$/)
})
