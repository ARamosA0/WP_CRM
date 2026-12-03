import { existsSync, readFileSync } from 'node:fs'
import { dirname, join } from 'node:path'
import { fileURLToPath } from 'node:url'
import { expect, test } from 'vitest'
import { manifest } from '../pwa-manifest'
import { palette } from '../src/styles/contrast'

const appDir = join(dirname(fileURLToPath(import.meta.url)), '..')
const publicDir = join(appDir, 'public')

type Icon = NonNullable<typeof manifest.icons>[number]

// A missing purpose means "any" (W3C manifest).
function purposes(icon: Icon): string[] {
  if (Array.isArray(icon.purpose)) return [...icon.purpose]
  return (icon.purpose ?? 'any').split(/\s+/)
}

// Width and height from the IHDR chunk, which a valid PNG always has first.
function pngSize(file: string): { width: number; height: number } {
  const bytes = readFileSync(file)
  expect(bytes.subarray(0, 8).toString('hex'), `${file}: firma PNG`).toBe('89504e470d0a1a0a')
  expect(bytes.subarray(12, 16).toString('latin1'), `${file}: IHDR`).toBe('IHDR')
  return { width: bytes.readUInt32BE(16), height: bytes.readUInt32BE(20) }
}

test('nombre y nombre corto son "Casero"', () => {
  expect(manifest.name).toBe('Casero')
  expect(manifest.short_name).toBe('Casero')
})

test('se abre como app (display standalone)', () => {
  expect(manifest.display).toBe('standalone')
})

test('el idioma es es-PE', () => {
  expect(manifest.lang).toBe('es-PE')
})

test('arranca en /hoy', () => {
  expect(manifest.start_url).toBe('/hoy')
})

test('theme_color es el amarillo del letrero de la paleta', () => {
  // Both undefined would be equal: the guard keeps that from passing.
  expect(manifest.theme_color, 'theme_color').toBeDefined()
  expect(manifest.theme_color).toBe(palette.amarillo)
})

test.each([
  ['192x192', 'any'],
  ['512x512', 'any'],
  ['512x512', 'maskable'],
])('declara un ícono PNG %s con propósito %s', (size, purpose) => {
  const icon = (manifest.icons ?? []).find(
    (i) => i.sizes === size && i.type === 'image/png' && purposes(i).includes(purpose),
  )
  expect(icon, `ícono ${size} ${purpose}`).toBeDefined()
})

test('cada ícono del manifest es un PNG de public/ del tamaño que declara', () => {
  const icons = manifest.icons ?? []
  expect(icons).not.toHaveLength(0)
  for (const icon of icons) {
    expect(icon.type, icon.src).toBe('image/png')
    const declared = /^(\d+)x(\d+)$/.exec(icon.sizes ?? '')
    expect(declared, `${icon.src}: sizes "${icon.sizes}"`).not.toBeNull()
    const file = join(publicDir, icon.src)
    expect(existsSync(file), `${file} no existe`).toBe(true)
    expect(pngSize(file), icon.src).toEqual({ width: Number(declared?.[1]), height: Number(declared?.[2]) })
  }
})

test('vite.config.ts usa este manifest y no una copia', () => {
  const config = readFileSync(join(appDir, 'vite.config.ts'), 'utf8')
  expect(config).toMatch(/from\s+['"]\.\/pwa-manifest(?:\.ts)?['"]/)
  expect(config).not.toMatch(/short_name|theme_color|start_url/)
})
