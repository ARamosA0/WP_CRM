import { expect, test } from '@playwright/test'

// Story 3: the public landing, built as static HTML (frontend/landing) and
// served by scripts/e2e.sh on :4174. A search engine or Meta's review reads
// it without JavaScript, so these tests turn it off.
const landing = process.env.E2E_LANDING_URL ?? 'http://localhost:4174'

test.describe('sin JavaScript', () => {
  test.use({ javaScriptEnabled: false })

  test('la landing muestra la marca, los servicios, los planes y las preguntas, sin desbordarse', async ({ page }) => {
    await page.goto(landing)
    const banner = page.getByRole('banner')
    await expect(banner.getByText('NIMBRA', { exact: true })).toBeVisible()
    await expect(banner.getByText('Conecta. Organiza. Crece.')).toBeVisible()
    await expect(page.getByRole('heading', { level: 1 })).toBeVisible()
    for (const s of ['Conecta', 'Organiza', 'Crece']) {
      await expect(page.getByRole('region', { name: s })).toBeVisible()
    }

    const plans = page.locator('ol[aria-label="Planes"] > li')
    await expect(plans).toHaveCount(4)
    await expect(plans.nth(1)).toContainText('S/ 30')
    await expect(plans.nth(1)).toContainText('2 usuarios')

    // The questions open without JavaScript (<details>).
    const question = page.getByText('¿Tengo que dejar de usar WhatsApp en mi celular?')
    await question.click()
    await expect(page.getByText('Los mensajes llegan a los dos lados', { exact: false })).toBeVisible()

    const overflow = await page.evaluate(() => document.documentElement.scrollWidth - document.documentElement.clientWidth)
    expect(overflow, 'la página se desborda a lo ancho').toBeLessThanOrEqual(0)
  })

  test('el contacto abre WhatsApp con el número de la plataforma', async ({ page }) => {
    await page.goto(landing)
    const contact = page.getByRole('main').getByRole('link', { name: 'Escríbenos por WhatsApp' })
    await expect(contact).toHaveAttribute('href', /^https:\/\/wa\.me\/51991356969\?/)
  })

  test('las páginas legales tienen su dirección y se abren desde el pie', async ({ page }) => {
    for (const [name, path] of [
      ['Política de privacidad', '/privacidad'],
      ['Términos y condiciones', '/terminos'],
      ['Eliminación de datos', '/eliminacion-de-datos'],
    ] as const) {
      await page.goto(landing)
      await page.getByRole('contentinfo').getByRole('link', { name }).click()
      await expect(page).toHaveURL(`${landing}${path}`)
      await expect(page.getByRole('heading', { level: 1 })).toHaveText(name)
      // Its own address works on its own, too (what Meta's review opens).
      const res = await page.request.get(`${landing}${path}`)
      expect(res.status()).toBe(200)
    }
  })
})

test('"Crear cuenta gratis" lleva al registro de la app', async ({ page }) => {
  await page.goto(landing)
  await page.getByRole('link', { name: 'Crear cuenta gratis' }).first().click()
  await expect(page).toHaveURL(/\/registro$/)
  await expect(page.getByLabel('Nombre de tu negocio')).toBeVisible()
})
