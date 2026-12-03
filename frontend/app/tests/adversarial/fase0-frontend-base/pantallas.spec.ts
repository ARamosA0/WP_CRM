// Adversarial: screen sizes, extreme names, 200 % text, touch targets and the
// identity rules (docs/design/identidad-visual.md) measured in a real browser.
import { expect, test } from '@playwright/test'
import {
  auditarIdentidad,
  correoNuevo,
  crearCuentaPorApi,
  desbordeHorizontal,
  esperarPantalla,
  llenarRegistro,
  PUBLICAS,
  SECCIONES,
  textoAl200,
} from './helpers'

const soloCelular = () => test.skip(test.info().project.name !== 'celular', 'basta un tamaño: fija su propio viewport')
const soloPc = () => test.skip(test.info().project.name !== 'pc', 'basta un tamaño: fija su propio viewport')

test('320 px: las pantallas públicas y las 4 secciones caben sin scroll horizontal', async ({ page }, info) => {
  soloCelular()
  await page.setViewportSize({ width: 320, height: 568 })
  for (const path of PUBLICAS) {
    await page.goto(path)
    await esperarPantalla(page)
    expect(await desbordeHorizontal(page), `${path} a 320 px`).toBe(0)
  }
  await crearCuentaPorApi(page, info)
  for (const path of SECCIONES) {
    await page.goto(path)
    await esperarPantalla(page)
    expect(await desbordeHorizontal(page), `${path} a 320 px`).toBe(0)
    const nav = (await page.getByRole('navigation', { name: 'Principal' }).boundingBox())!
    expect(nav.x, 'la barra empieza en el borde').toBe(0)
    expect(nav.width, 'la barra ocupa el ancho').toBe(320)
  }
})

test('80 emojis en el negocio y en el nombre: Hoy saluda completo y ni la barra ni el saludo se rompen a 320 px', async ({ page }, info) => {
  soloCelular()
  await page.setViewportSize({ width: 320, height: 568 })
  // 80 code points each, the most the API takes: plain emojis of the counter.
  const surtido = ['🏪', '👞', '🧵', '🛒', '😀', '🥳', '👟', '🧶']
  const negocio = Array.from({ length: 80 }, (_, i) => surtido[i % surtido.length]).join('')
  const nombre = '😀'.repeat(80)
  await page.goto('/registro')
  await llenarRegistro(page, { negocio, nombre, correo: correoNuevo(info, 'emojis'), clave: 'ñandú-2026' })
  await page.getByRole('button', { name: 'Crear cuenta gratis' }).click()
  await expect(page).toHaveURL(/\/hoy$/)

  // The greeting shows the very same text (no truncation, no mojibake).
  await expect(page.getByText(`Hola, ${nombre}`, { exact: true })).toBeVisible()
  await expect(page.getByText(negocio, { exact: true })).toBeVisible()
  expect(await desbordeHorizontal(page), 'scroll horizontal a 320 px').toBe(0)

  // The bar: fixed at the bottom, the whole width, its 4 links in one row
  // and inside the screen.
  const nav = page.getByRole('navigation', { name: 'Principal' })
  const barra = (await nav.boundingBox())!
  expect(barra.x).toBe(0)
  expect(barra.width).toBe(320)
  expect(barra.y + barra.height).toBeCloseTo(568, 0)
  const enlaces = await nav.getByRole('link').evaluateAll((els) =>
    els.map((e) => {
      const r = e.getBoundingClientRect()
      return { top: r.top, left: r.left, right: r.right }
    }),
  )
  expect(enlaces).toHaveLength(4)
  for (const e of enlaces) {
    expect(e.top).toBe(enlaces[0]!.top)
    expect(e.left).toBeGreaterThanOrEqual(0)
    expect(e.right).toBeLessThanOrEqual(320)
  }

  // Scrolled to the end, nothing of the content stays under the bar.
  await page.evaluate(() => window.scrollTo(0, document.documentElement.scrollHeight))
  const vacio = (await page.getByText('Aquí verás a quién contestar y a quién dar seguimiento.').boundingBox())!
  const barraAlFinal = (await nav.boundingBox())!
  expect(vacio.y + vacio.height, 'el final del contenido queda sobre la barra').toBeLessThanOrEqual(barraAlFinal.y)
  await info.attach('hoy-80-emojis-320px', { body: await page.screenshot(), contentType: 'image/png' })
})

test('320 px: un negocio y un nombre de 80 letras sin espacios no obligan a scroll horizontal', async ({ page }, info) => {
  // WCAG 2.1 SC 1.4.10 (AA, reflow a 320 px) y el ataque "pantalla de 320 px"
  // de la Tarea 20. La API acepta hasta 80 caracteres (Tarea 18).
  soloCelular()
  await page.setViewportSize({ width: 320, height: 568 })
  const negocio = 'ZapateríaLupita'.repeat(5) + 'Lima.'
  const nombre = 'Guadalupe'.repeat(8) + 'Ramos'.slice(0, 8)
  expect([...negocio]).toHaveLength(80)
  expect([...nombre].length).toBeLessThanOrEqual(80)
  await crearCuentaPorApi(page, info, { negocio, nombre })
  await page.goto('/hoy')
  await expect(page.getByText(negocio, { exact: true })).toBeVisible()
  await info.attach('hoy-80-letras-320px', { body: await page.screenshot(), contentType: 'image/png' })
  expect(await desbordeHorizontal(page), 'px de más a lo ancho en /hoy a 320 px').toBe(0)
})

test('200 % de texto: nada se sale de la pantalla ni se encima (letrero, barra y formularios)', async ({ page }, info) => {
  // WCAG 2.1 SC 1.4.4 (AA) y el ataque "zoom de texto al 200 %" de la Tarea 20.
  await crearCuentaPorApi(page, info)
  for (const path of ['/registro', '/ingresar', ...SECCIONES]) {
    await page.goto(path)
    await esperarPantalla(page)
    await textoAl200(page)
    await expect.poll(() => page.evaluate(() => getComputedStyle(document.documentElement).fontSize)).toBe('32px')

    expect(await desbordeHorizontal(page), `${path}: scroll horizontal`).toBe(0)
    const problemas = await page.evaluate(() => {
      const out: string[] = []
      const vw = document.documentElement.clientWidth
      // Block boxes whose text does not fit inside them.
      for (const el of document.querySelectorAll<HTMLElement>('h1, label, button, p, select, input')) {
        if (el.scrollWidth > el.clientWidth + 1) out.push(`${el.tagName} "${el.textContent?.trim()}" se corta`)
      }
      // Every visible text box stays inside the screen.
      for (const el of document.querySelectorAll<HTMLElement>('h1, label, button, a, p, span')) {
        const r = el.getBoundingClientRect()
        if (r.width > 0 && (r.left < -1 || r.right > vw + 1)) out.push(`${el.tagName} "${el.textContent?.trim()}" fuera de la pantalla`)
      }
      // The navigation labels do not run into each other.
      const etiquetas = [...document.querySelectorAll('nav a span')].map((s) => ({ t: s.textContent, r: s.getBoundingClientRect() }))
      for (let i = 0; i < etiquetas.length; i++) {
        for (let j = i + 1; j < etiquetas.length; j++) {
          const a = etiquetas[i]!.r
          const b = etiquetas[j]!.r
          const seEnciman = a.left < b.right && b.left < a.right && a.top < b.bottom && b.top < a.bottom
          if (seEnciman) out.push(`"${etiquetas[i]!.t}" y "${etiquetas[j]!.t}" se enciman`)
        }
      }
      return out
    })
    expect(problemas, `${path} al 200 %`).toEqual([])
  }
})

for (const path of [...PUBLICAS, '/hoy', '/mas']) {
  test(`toques de 44 × 44 px como mínimo en ${path}`, async ({ page }, info) => {
    // docs/design/identidad-visual.md, Forma: "Toques: 44 × 44 px como mínimo
    // en todo lo que se toca"; Principios: "los toques 44 px".
    soloCelular()
    if (!PUBLICAS.includes(path as (typeof PUBLICAS)[number])) await crearCuentaPorApi(page, info)
    await page.goto(path)
    await esperarPantalla(page)
    const chicos = await page.evaluate(() =>
      [...document.querySelectorAll<HTMLElement>('a[href], button, input, select, [role="button"]')]
        .map((el) => ({ el, r: el.getBoundingClientRect() }))
        .filter(({ r }) => r.width > 0 && r.height > 0)
        .filter(({ r }) => r.width < 43.5 || r.height < 43.5)
        .map(({ el, r }) => `${el.tagName} "${el.textContent?.trim()}" ${Math.round(r.width)}×${Math.round(r.height)}`),
    )
    expect(chicos, `controles de menos de 44 × 44 px en ${path}`).toEqual([])
  })
}

test('pantallas reales: contraste AA, texto ≥ 13 px, sin cursivas ni sombras; Bungee y mayúsculas solo en el letrero', async ({ page }, info) => {
  for (const path of ['/registro', '/ingresar', '/recuperar']) {
    await page.goto(path)
    await esperarPantalla(page)
    expect(await auditarIdentidad(page), path).toEqual([])
  }
  await crearCuentaPorApi(page, info)
  for (const path of SECCIONES) {
    await page.goto(path)
    await esperarPantalla(page)
    expect(await auditarIdentidad(page), path).toEqual([])
  }
})

test('desde 1024 px el menú lateral mide 256 px; por debajo hay barra inferior de 64 px; letrero de 28 y 33 px', async ({ page }, info) => {
  soloPc()
  await crearCuentaPorApi(page, info)
  const nav = page.getByRole('navigation', { name: 'Principal' })

  await page.setViewportSize({ width: 1024, height: 768 })
  await page.goto('/hoy')
  await esperarPantalla(page)
  const lateral = (await nav.boundingBox())!
  expect([lateral.x, lateral.width]).toEqual([0, 256])
  expect(await page.getByRole('heading', { level: 1 }).evaluate((h) => getComputedStyle(h).fontSize)).toBe('33px')

  await page.setViewportSize({ width: 1023, height: 768 })
  const barra = (await nav.boundingBox())!
  expect(barra.y + barra.height).toBeCloseTo(768, 0)
  expect(barra.width).toBe(1023)
  const alto = await nav.getByRole('link', { name: 'Hoy' }).evaluate((a) => a.getBoundingClientRect().height)
  expect(alto).toBe(64)
  expect(await page.getByRole('heading', { level: 1 }).evaluate((h) => getComputedStyle(h).fontSize)).toBe('28px')
})
