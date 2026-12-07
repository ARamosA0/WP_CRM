// Adversarial (story 3): the prices section with odd catalogs. The landing
// writes whatever catalog/plans.json says, so a catalog that is still valid
// for the backend (one plan, no free plan, no "adds", big prices, HTML and
// emojis in the names) must still give a page that is true and readable.
import { afterEach, describe, expect, test, vi } from 'vitest'
import { GRATIS, catalogo, plan, pregunta, render, texto, usuariosAdicionales } from './helpers'

afterEach(() => vi.restoreAllMocks())

const planes = (doc: Document) => [...doc.querySelectorAll('ol[aria-label="Planes"] > li')]

describe('catálogo con datos raros', () => {
  test('un plan sin agregados no deja "Todo lo de …, más:" seguido de una lista vacía', async () => {
    const { doc } = await render('/', { catalog: catalogo(GRATIS, plan({ code: 'plan-35', name: 'Plan 35', adds: [] })) })
    const li = planes(doc)[1]!
    const listas = [...li.querySelectorAll('ul')]
    for (const ul of listas) expect(ul.children.length, `lista vacía en "${texto(li)}"`).toBeGreaterThan(0)
    expect(texto(li)).not.toMatch(/más:$/)
  })

  test('nombres con HTML y emojis se escriben como texto, sin crear elementos', async () => {
    const malo = '<img src=x onerror=alert(1)><script>alert(1)</script>"\'&'
    const { html, doc } = await render('/', {
      catalog: catalogo(
        { ...GRATIS, name: `Gratis 🎉👩🏽‍💻 ${malo}`, adds: [`Chats 💬 ${malo}`] },
        plan({ code: 'x', name: `Plan <b>X</b> 🇵🇪`, adds: ['Ñandú «ÁÉÍÓÚ» 𝔘𝔫𝔦𝔠𝔬𝔡𝔢'] }),
      ),
    })
    expect(html).not.toMatch(/<script/i)
    expect(html).not.toMatch(/<img src=x/i)
    for (const el of doc.querySelectorAll('*')) for (const a of el.attributes) expect(a.name).not.toMatch(/^on/i)
    expect(doc.querySelector('ol[aria-label="Planes"] b')).toBeNull()
    expect(texto(planes(doc)[0])).toContain('Gratis 🎉👩🏽‍💻 <img src=x')
    expect(texto(planes(doc)[1])).toContain('Ñandú «ÁÉÍÓÚ» 𝔘𝔫𝔦𝔠𝔬𝔡𝔢')
    expect(texto(planes(doc)[1])).toContain('Todo lo de Gratis 🎉👩🏽‍💻')
  })

  test('un solo plan (Gratis): la FAQ no ofrece "planes desde S/ 0 al mes" ni habla de planes de pago que no existen', async () => {
    const { doc } = await render('/', { catalog: catalogo(GRATIS) })
    const cuanto = pregunta(doc, /Cuánto cuesta/)
    expect(cuanto, cuanto).not.toMatch(/desde S\/ 0\b/)
    expect(usuariosAdicionales(doc)).not.toMatch(/planes de pago se podrán contratar/)
  })

  test('sin plan gratis: la FAQ y la frase de precios no prometen un "plan Gratis" que no existe', async () => {
    const { doc } = await render('/', {
      catalog: catalogo(plan({ code: 'plan-30', name: 'Plan 30' }), plan({ code: 'plan-60', name: 'Plan 60', monthly_price: 60 })),
    })
    const cuanto = pregunta(doc, /Cuánto cuesta/)
    expect(cuanto, cuanto).not.toMatch(/plan Gratis/)
    const frase = usuariosAdicionales(doc)
    expect(frase, frase).not.toMatch(/empiezas con el plan Gratis/)
  })

  test('catálogo vacío: la frase de usuarios adicionales no queda rota ("cuesta, sin tope")', async () => {
    const { doc } = await render('/', { catalog: catalogo() })
    const frase = usuariosAdicionales(doc)
    expect(frase, frase).not.toMatch(/cuesta\s*,/)
  })

  test('precios de pago distintos: la frase nombra cada plan una sola vez y se lee bien', async () => {
    const { doc } = await render('/', {
      catalog: catalogo(
        GRATIS,
        plan({ code: 'a', name: 'Plan A', extra_user_price: 5 }),
        plan({ code: 'b', name: 'Plan B', monthly_price: 60, extra_user_price: 4 }),
      ),
    })
    const frase = usuariosAdicionales(doc)
    expect(frase).toMatch(/S\/ 10 al mes en el plan Gratis/)
    expect(frase).toMatch(/S\/ 5 en el Plan A/)
    expect(frase).toMatch(/S\/ 4 en el Plan B/)
    expect(frase, frase).not.toMatch(/\s,/)
  })

  test('precios grandes se escriben como número, nunca en notación científica', async () => {
    const { doc } = await render('/', {
      catalog: catalogo(GRATIS, plan({ monthly_price: 2147483647, extra_user_price: 1e21 })),
    })
    const li = texto(planes(doc)[1])
    expect(li).toMatch(/S\/ 2[ ,.]?147[ ,.]?483[ ,.]?647 al mes/)
    expect(texto(doc.body)).not.toMatch(/e\+\d/)
  })

  test('un precio con decimales (S/ 29.9) no se muestra a medias: o falla el build o se escribe S/ 29.90', async () => {
    let html: string
    try {
      ;({ html } = await render('/', { catalog: catalogo(GRATIS, plan({ monthly_price: 29.9 })) }))
    } catch {
      return // rechazarlo es correcto: el catálogo es en soles enteros
    }
    expect(html).not.toMatch(/S\/(\s|&nbsp;|\u00a0)29\.9(?!0)/)
  })

  test('un catálogo inválido (precio negativo, 0 usuarios) hace fallar el render en vez de publicarse', async () => {
    for (const malo of [plan({ monthly_price: -30 }), plan({ included_users: 0 }), plan({ extra_user_price: -1 })]) {
      await expect(render('/', { catalog: catalogo(GRATIS, malo) }), JSON.stringify(malo)).rejects.toThrow()
    }
  })

  test('agregados o códigos repetidos no producen claves duplicadas de React', async () => {
    const errores = vi.spyOn(console, 'error').mockImplementation(() => {})
    await render('/', {
      catalog: catalogo({ ...GRATIS, adds: ['Chats', 'Chats'] }, plan({ code: 'gratis', name: 'Otro con el mismo código' })),
    })
    const claves = errores.mock.calls.filter((c) => /same key/i.test(String(c[0])))
    expect(claves, 'console.error de React por claves duplicadas').toEqual([])
  })

  test('100 planes con 50 agregados cada uno: la página se arma y pesa menos de 1 MB', async () => {
    const muchos = Array.from({ length: 100 }, (_, i) =>
      plan({ code: `p${i}`, name: `Plan ${i}`, monthly_price: i + 1, adds: Array.from({ length: 50 }, (_, j) => `Agregado ${i}-${j}`) }),
    )
    const { html, doc } = await render('/', { catalog: catalogo(GRATIS, ...muchos) })
    expect(planes(doc)).toHaveLength(101)
    expect(html.length).toBeLessThan(1_000_000)
  })
})
