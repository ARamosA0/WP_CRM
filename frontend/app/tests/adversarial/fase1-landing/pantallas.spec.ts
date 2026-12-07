// Adversarial (story 3): the landing and its legal pages in a phone, a
// tablet and a PC, at 320 px, with the text at 200 % and with an odd
// catalog. Nothing may scroll sideways and nothing may be cut off.
import { expect, test } from '@playwright/test'
import { abrir, conCatalogo, desbordeHorizontal, PAGINAS, recortados, textoAl200 } from './helpers'

test.use({ javaScriptEnabled: false })

const soloCelular = () => test.skip(test.info().project.name !== 'celular', 'basta un tamaño: fija su propio viewport')

for (const path of PAGINAS) {
  test(`${path}: en este tamaño no se desborda ni recorta nada`, async ({ page }) => {
    await abrir(page, path)
    expect(await desbordeHorizontal(page), 'scroll horizontal').toBe(0)
    expect(await recortados(page)).toEqual([])
  })

  test(`${path}: con el texto al 200 % no se desborda ni recorta nada`, async ({ page }) => {
    await abrir(page, path)
    await textoAl200(page)
    expect(await desbordeHorizontal(page), 'scroll horizontal').toBe(0)
    expect(await recortados(page)).toEqual([])
  })
}

test('320 px (el celular más angosto): ninguna página se desborda', async ({ page }) => {
  soloCelular()
  await page.setViewportSize({ width: 320, height: 568 })
  const malas: string[] = []
  for (const path of PAGINAS) {
    await abrir(page, path)
    const d = await desbordeHorizontal(page)
    if (d > 0) malas.push(`${path}: ${d}px de más`)
    for (const r of await recortados(page)) malas.push(`${path}: ${r}`)
  }
  expect(malas).toEqual([])
})

test('catálogo extremo (nombres largos, emojis, precios grandes, sin agregados): los planes no se recortan', async ({ page }) => {
  await conCatalogo(page, [
    { code: 'gratis', name: 'Gratis 🎉', monthly_price: 0, included_users: 1, extra_user_price: 10, adds: ['Chats 💬'] },
    {
      code: 'largo',
      name: 'Plan Emprendedor Superpoderoso Para Bodegas y Zapaterías del Barrio 👩🏽‍💻',
      monthly_price: 1234567,
      included_users: 999,
      extra_user_price: 5,
      adds: ['Almacenamientodearchivosilimitadosparasiemprejamásseborranada', '🇵🇪🇵🇪🇵🇪🇵🇪🇵🇪🇵🇪🇵🇪🇵🇪🇵🇪🇵🇪🇵🇪🇵🇪'],
    },
    { code: 'vacio', name: 'Plan 99', monthly_price: 99999, included_users: 6, extra_user_price: 5, adds: [] },
  ])
  const malas = [...(await recortados(page)), `desborde ${await desbordeHorizontal(page)}px`].filter((x) => x !== 'desborde 0px')
  expect(malas).toEqual([])
})

test('catálogo con un precio de 4 cifras (S/ 1500) y el texto al 200 %: el precio se ve entero', async ({ page }) => {
  await conCatalogo(page, [
    { code: 'gratis', name: 'Gratis', monthly_price: 0, included_users: 1, extra_user_price: 10, adds: ['Chats'] },
    { code: 'caro', name: 'Plan caro', monthly_price: 1500, included_users: 2, extra_user_price: 5, adds: ['Todo'] },
  ])
  await textoAl200(page)
  const precio = page.locator('ol[aria-label="Planes"] > li').nth(1).getByText(/1500/)
  const caja = (await precio.boundingBox())!
  const li = (await page.locator('ol[aria-label="Planes"] > li').nth(1).boundingBox())!
  expect(caja.x + caja.width, 'el precio sale de su plan').toBeLessThanOrEqual(li.x + li.width + 1)
})
