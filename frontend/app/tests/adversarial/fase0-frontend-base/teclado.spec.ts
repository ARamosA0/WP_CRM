// Adversarial: keyboard only. docs/design/identidad-visual.md, Forma: "Foco:
// anillo de 3 px en añil con 2 px de separación, visible con teclado".
import { expect, test, type Page } from '@playwright/test'
import { contarPeticiones, correoNuevo, crearCuentaPorApi, esperarPantalla, llenarRegistro, textoAl200 } from './helpers'

type Foco = { nombre: string; anillo: string; visibleConTeclado: boolean }

// foco describes the focused element: its name (label, or text) and its
// focus ring as the browser paints it.
function foco(page: Page): Promise<Foco> {
  return page.evaluate(() => {
    const el = document.activeElement as HTMLElement
    const cs = getComputedStyle(el)
    const etiqueta = (el as HTMLInputElement).labels?.[0]?.textContent
    return {
      nombre: (etiqueta ?? el.textContent ?? el.tagName).trim(),
      anillo: `${cs.outlineStyle} ${cs.outlineWidth} ${cs.outlineColor} ${cs.outlineOffset}`,
      visibleConTeclado: el.matches(':focus-visible'),
    }
  })
}

const ANILLO = 'solid 3px rgb(38, 48, 110) 2px'

async function tabHasta(page: Page, nombre: string, max = 12): Promise<Foco> {
  for (let i = 0; i < max; i++) {
    await page.keyboard.press('Tab')
    const f = await foco(page)
    if (f.nombre === nombre) return f
  }
  throw new Error(`Tab nunca llegó a "${nombre}"`)
}

test('solo con teclado se crea la cuenta: el orden sigue la pantalla y cada control muestra el anillo', async ({ page }, info) => {
  await page.goto('/registro')
  await esperarPantalla(page)
  const orden = ['Nombre de tu negocio', 'Giro', 'Tu nombre', 'Correo', 'Contraseña', 'Crear cuenta gratis', 'Ya tengo cuenta']
  const escribir: Record<string, string> = {
    'Nombre de tu negocio': 'Bodega Don Lucho',
    'Tu nombre': 'Lucho',
    Correo: correoNuevo(info, 'teclado'),
    Contraseña: 'ñandú-2026',
  }
  const vistos: Foco[] = []
  for (const esperado of orden) {
    await page.keyboard.press('Tab')
    const f = await foco(page)
    vistos.push(f)
    if (escribir[esperado]) await page.keyboard.type(escribir[esperado])
    if (esperado === 'Giro') await page.keyboard.press('ArrowDown')
  }
  expect(vistos.map((f) => f.nombre)).toEqual(orden)
  for (const f of vistos) {
    expect(f.visibleConTeclado, `"${f.nombre}" coincide con :focus-visible`).toBe(true)
    expect(f.anillo, `anillo de "${f.nombre}"`).toBe(ANILLO)
  }
  await expect(page.getByLabel('Giro')).toHaveValue('zapateria')

  await page.keyboard.press('Shift+Tab')
  expect((await foco(page)).nombre).toBe('Crear cuenta gratis')
  await page.keyboard.press('Enter')
  await expect(page).toHaveURL(/\/hoy$/)
  await expect(page.getByText('Hola, Lucho', { exact: true })).toBeVisible()
})

test('solo con teclado en la app: la navegación y "Cerrar sesión" muestran el anillo y Enter los usa', async ({ page }, info) => {
  await crearCuentaPorApi(page, info)
  await page.goto('/hoy')
  await esperarPantalla(page)
  for (const seccion of ['Hoy', 'Chats', 'Clientes', 'Más']) {
    const f = await tabHasta(page, seccion)
    expect(f.visibleConTeclado, seccion).toBe(true)
    expect(f.anillo, `anillo de "${seccion}"`).toBe(ANILLO)
  }
  await page.keyboard.press('Enter')
  await expect(page).toHaveURL(/\/mas$/)
  const nav = page.getByRole('navigation', { name: 'Principal' })
  await expect(nav.getByRole('link', { name: 'Más' })).toHaveAttribute('aria-current', 'page')

  const f = await tabHasta(page, 'Cerrar sesión')
  expect(f.visibleConTeclado).toBe(true)
  expect(f.anillo).toBe(ANILLO)
  await page.keyboard.press('Enter')
  await expect(page).toHaveURL(/\/ingresar$/)
})

for (const caso of [
  { nombre: 'celular apaisado 568 × 320', w: 568, h: 320, zoom: false },
  { nombre: 'celular apaisado 844 × 390', w: 844, h: 390, zoom: false },
  { nombre: '320 × 568 con texto al 200 %', w: 320, h: 568, zoom: true },
]) {
  test(`el foco en "Cerrar sesión" no queda tapado por la barra inferior (${caso.nombre})`, async ({ page }, info) => {
    test.skip(info.project.name !== 'celular', 'fija su propio viewport')
    await crearCuentaPorApi(page, info)
    await page.setViewportSize({ width: caso.w, height: caso.h })
    await page.goto('/mas')
    await esperarPantalla(page)
    if (caso.zoom) await textoAl200(page)
    await tabHasta(page, 'Cerrar sesión')
    const [boton, barra] = await page.evaluate(() => {
      const r = (document.activeElement as HTMLElement).getBoundingClientRect()
      const n = document.querySelector('nav')!.getBoundingClientRect()
      return [
        { top: r.top, bottom: r.bottom },
        { top: n.top, bottom: n.bottom },
      ]
    })
    expect(boton.top, 'el botón empieza dentro de la pantalla').toBeGreaterThanOrEqual(0)
    expect(boton.bottom, 'el botón termina sobre la barra').toBeLessThanOrEqual(barra.top + 0.5)
  })
}

test('Enter dos veces seguidas en el registro crea una sola cuenta', async ({ page }, info) => {
  const signups = contarPeticiones(page, 'POST', '/api/auth/signup')
  await page.goto('/registro')
  await llenarRegistro(page, { negocio: 'Sastrería Don Pepe', nombre: 'Pepe', correo: correoNuevo(info, 'enter'), clave: 'ñandú-2026' })
  await page.getByLabel('Contraseña').focus()
  await page.keyboard.press('Enter')
  await page.keyboard.press('Enter')
  await expect(page).toHaveURL(/\/hoy$/)
  await expect(page.getByText('Hola, Pepe', { exact: true })).toBeVisible()
  expect(signups).toHaveLength(1)
})
