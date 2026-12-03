import { expect, test } from '@playwright/test'

test('registro lleva a Hoy y la navegación se adapta al tamaño', async ({ page }, info) => {
  const email = `e2e+${Date.now()}-${info.project.name}@example.com`
  await page.goto('/registro')
  await page.getByLabel('Nombre de tu negocio').fill('Zapatería Lupita')
  await page.getByLabel('Giro').selectOption({ label: 'Zapatería' })
  await page.getByLabel('Tu nombre').fill('Lupita')
  await page.getByLabel('Correo').fill(email)
  await page.getByLabel('Contraseña').fill('ñandú-2026')
  await page.getByRole('button', { name: 'Crear cuenta gratis' }).click()

  await expect(page).toHaveURL(/\/hoy$/)
  await expect(page.getByText('Zapatería Lupita', { exact: true })).toBeVisible()
  await expect(page.getByText('Hola, Lupita', { exact: true })).toBeVisible()

  const box = (await page.getByRole('navigation', { name: 'Principal' }).boundingBox())!
  const vp = page.viewportSize()!
  if (info.project.name === 'pc') expect(box.x + box.width).toBeLessThan(320) // side menu
  else expect(box.y).toBeGreaterThan(vp.height * 0.8) // bottom bar
})
