import { readFileSync } from 'node:fs'
import { dirname, join } from 'node:path'
import { fileURLToPath } from 'node:url'
import { expect, test } from 'vitest'
import { contrastPairs, contrastRatio, palette } from './contrast'

// Copied by hand from docs/design/identidad-visual.md, table "Paleta".
// If the doc changes, this literal changes with it: code, tokens and doc
// cannot drift apart.
const DOC_PALETTE = {
  tinta: '#1B1E33',
  anil: '#26306E',
  amarillo: '#FFC629',
  papel: '#F2F3F7',
  blanco: '#FFFFFF',
  gris: '#565B70',
  chicha: '#BF1E62',
  rojo: '#B42318',
  verde: '#1E7148',
  borde: '#7C8299',
  anilSuave: '#E6E8F4',
}

// Copied by hand from the same doc, table "Pares de contraste": text,
// background (hex written out, not taken from the palette) and the contrast
// the doc states, rounded to two decimals.
const DOC_PAIRS = [
  { texto: 'Tinta', fondo: 'Blanco', fg: '#1B1E33', bg: '#FFFFFF', ratio: 16.4 },
  { texto: 'Tinta', fondo: 'Papel', fg: '#1B1E33', bg: '#F2F3F7', ratio: 14.79 },
  { texto: 'Añil', fondo: 'Blanco', fg: '#26306E', bg: '#FFFFFF', ratio: 12.14 },
  { texto: 'Añil', fondo: 'Papel', fg: '#26306E', bg: '#F2F3F7', ratio: 10.95 },
  { texto: 'Blanco', fondo: 'Añil', fg: '#FFFFFF', bg: '#26306E', ratio: 12.14 },
  { texto: 'Añil', fondo: 'Amarillo', fg: '#26306E', bg: '#FFC629', ratio: 7.72 },
  { texto: 'Tinta', fondo: 'Amarillo', fg: '#1B1E33', bg: '#FFC629', ratio: 10.44 },
  { texto: 'Gris', fondo: 'Blanco', fg: '#565B70', bg: '#FFFFFF', ratio: 6.72 },
  { texto: 'Gris', fondo: 'Papel', fg: '#565B70', bg: '#F2F3F7', ratio: 6.06 },
  { texto: 'Añil', fondo: 'Añil suave', fg: '#26306E', bg: '#E6E8F4', ratio: 9.95 },
  { texto: 'Gris', fondo: 'Añil suave', fg: '#565B70', bg: '#E6E8F4', ratio: 5.51 },
  { texto: 'Rosa chicha', fondo: 'Blanco', fg: '#BF1E62', bg: '#FFFFFF', ratio: 5.87 },
  { texto: 'Blanco', fondo: 'Rosa chicha', fg: '#FFFFFF', bg: '#BF1E62', ratio: 5.87 },
  { texto: 'Rojo', fondo: 'Blanco', fg: '#B42318', bg: '#FFFFFF', ratio: 6.57 },
  { texto: 'Rojo', fondo: 'Papel', fg: '#B42318', bg: '#F2F3F7', ratio: 5.93 },
  { texto: 'Verde', fondo: 'Blanco', fg: '#1E7148', bg: '#FFFFFF', ratio: 5.98 },
  { texto: 'Blanco', fondo: 'Verde', fg: '#FFFFFF', bg: '#1E7148', ratio: 5.98 },
]

const here = dirname(fileURLToPath(import.meta.url))

// The contents of every `@theme … { … }` block, without comments.
function themeBlocks(css: string): string {
  const source = css.replace(/\/\*[\s\S]*?\*\//g, '')
  const start = /@theme\b[^{;]*\{/g
  const blocks: string[] = []
  for (let m = start.exec(source); m; m = start.exec(source)) {
    let depth = 1
    let i = start.lastIndex
    for (; i < source.length && depth > 0; i++) {
      if (source[i] === '{') depth++
      else if (source[i] === '}') depth--
    }
    blocks.push(source.slice(start.lastIndex, i - 1))
  }
  return blocks.join('\n')
}

const kebab = (key: string) => key.replace(/[A-Z]/g, (c) => `-${c.toLowerCase()}`)

test.each(contrastPairs)('$name cumple AA (≥ 4.5)', ({ fg, bg }) => {
  expect(contrastRatio(fg, bg)).toBeGreaterThanOrEqual(4.5)
})

test('calcula negro sobre blanco = 21', () => {
  expect(contrastRatio('#000000', '#ffffff')).toBeCloseTo(21, 1)
})

test('calcula #777777 sobre blanco ≈ 4.48', () => {
  expect(contrastRatio('#777777', '#FFFFFF')).toBeCloseTo(4.48, 2)
})

test.each(DOC_PAIRS)('$texto sobre $fondo da $ratio, como dice el documento', ({ fg, bg, ratio }) => {
  expect(contrastRatio(fg, bg)).toBeCloseTo(ratio, 2)
})

test('es simétrico: el orden de los colores no cambia el contraste', () => {
  const ida = contrastRatio('#26306E', '#FFC629')
  expect(ida).toBeGreaterThan(1)
  expect(contrastRatio('#FFC629', '#26306E')).toBe(ida)
})

test('acepta el hex en mayúsculas o minúsculas', () => {
  const mayusculas = contrastRatio('#26306E', '#FFC629')
  expect(mayusculas).toBeCloseTo(7.72, 2)
  expect(contrastRatio('#26306e', '#ffc629')).toBe(mayusculas)
  expect(contrastRatio('#26306e', '#fFc629')).toBe(mayusculas)
})

test.each(['#FFF', 'red', '', '#GGGGGG', 'FFFFFF', '#FFFFFF00'])('rechaza %j como color', (malo) => {
  expect(() => contrastRatio(malo, '#FFFFFF')).toThrow()
  expect(() => contrastRatio('#FFFFFF', malo)).toThrow()
})

test('la paleta es exactamente la del documento', () => {
  expect(palette).toEqual(DOC_PALETTE)
})

test('los pares son exactamente los 17 del documento', () => {
  const combo = ({ fg, bg }: { fg: string; bg: string }) => `${fg} sobre ${bg}`
  expect(contrastPairs.map(combo).sort()).toEqual(DOC_PAIRS.map(combo).sort())
})

test('cada par usa colores de la paleta', () => {
  expect(contrastPairs).not.toHaveLength(0)
  const colores = Object.values(palette)
  for (const { name, fg, bg } of contrastPairs) {
    expect(colores, `${name}: texto`).toContain(fg)
    expect(colores, `${name}: fondo`).toContain(bg)
  }
})

test('theme.css define cada color de la paleta como --color-<nombre> en @theme', () => {
  const theme = themeBlocks(readFileSync(join(here, 'theme.css'), 'utf8'))
  for (const [key, hex] of Object.entries(DOC_PALETTE)) {
    const token = `--color-${kebab(key)}`
    const found = new RegExp(`(?<![\\w-])${token}\\s*:\\s*(#[0-9A-Fa-f]{6})\\s*;`).exec(theme)
    expect(found?.[1]?.toUpperCase(), token).toBe(hex)
  }
})

test('app.css importa theme.css', () => {
  const app = readFileSync(join(here, 'app.css'), 'utf8')
  expect(app).toMatch(/@import\s+(?:url\(\s*)?['"]\.\/theme\.css['"]/)
})
