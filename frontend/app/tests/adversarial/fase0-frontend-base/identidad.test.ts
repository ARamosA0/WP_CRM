// Adversarial: rules of docs/design/identidad-visual.md that contrast.test.ts
// does not check.
import { readFileSync } from 'node:fs'
import { dirname, join } from 'node:path'
import { fileURLToPath } from 'node:url'
import { expect, test } from 'vitest'
import { contrastRatio, palette } from '../../../src/styles/contrast'

const appDir = join(dirname(fileURLToPath(import.meta.url)), '..', '..', '..')

test.each([
  ['blanco', palette.blanco],
  ['papel', palette.papel],
])('el borde de los campos contrasta al menos 3:1 con %s (WCAG 1.4.11, citado en la paleta)', (_, fondo) => {
  expect(contrastRatio(palette.borde, fondo)).toBeGreaterThanOrEqual(3)
})

test('el error (rojo) en el borde de un campo contrasta al menos 3:1 con el blanco', () => {
  expect(contrastRatio(palette.rojo, palette.blanco)).toBeGreaterThanOrEqual(3)
})

test('index.html no impide acercar la pantalla (sin user-scalable=no ni maximum-scale menor que 2)', () => {
  const html = readFileSync(join(appDir, 'index.html'), 'utf8')
  const viewport = /<meta\s+name="viewport"\s+content="([^"]*)"/.exec(html)?.[1]
  expect(viewport, 'meta viewport').toBeDefined()
  expect(viewport).not.toMatch(/user-scalable\s*=\s*(no|0)/i)
  const max = /maximum-scale\s*=\s*([\d.]+)/i.exec(viewport!)?.[1]
  if (max !== undefined) expect(Number(max)).toBeGreaterThanOrEqual(2)
})

test('ningún tamaño de texto de theme.css baja de 13 px', () => {
  const css = readFileSync(join(appDir, 'src', 'styles', 'theme.css'), 'utf8')
  const tamaños = [...css.matchAll(/--text-[a-z0-9]+:\s*([\d.]+)rem;/g)].map((m) => Number(m[1]) * 16)
  expect(tamaños.length).toBeGreaterThan(0)
  for (const px of tamaños) expect(px).toBeGreaterThanOrEqual(13)
})
