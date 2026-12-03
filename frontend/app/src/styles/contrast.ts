// The palette of docs/design/identidad-visual.md and the text/background
// pairs the app uses. contrast.test.ts checks that every pair meets WCAG AA
// and that theme.css defines the same colors.

export const palette = {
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
} as const satisfies Readonly<Record<string, string>>

const p = palette

export const contrastPairs: Array<{ name: string; fg: string; bg: string }> = [
  { name: 'Tinta sobre blanco', fg: p.tinta, bg: p.blanco },
  { name: 'Tinta sobre papel', fg: p.tinta, bg: p.papel },
  { name: 'Añil sobre blanco', fg: p.anil, bg: p.blanco },
  { name: 'Añil sobre papel', fg: p.anil, bg: p.papel },
  { name: 'Blanco sobre añil', fg: p.blanco, bg: p.anil },
  { name: 'Añil sobre amarillo (letrero)', fg: p.anil, bg: p.amarillo },
  { name: 'Tinta sobre amarillo', fg: p.tinta, bg: p.amarillo },
  { name: 'Gris sobre blanco', fg: p.gris, bg: p.blanco },
  { name: 'Gris sobre papel', fg: p.gris, bg: p.papel },
  { name: 'Añil sobre añil suave', fg: p.anil, bg: p.anilSuave },
  { name: 'Gris sobre añil suave', fg: p.gris, bg: p.anilSuave },
  { name: 'Rosa chicha sobre blanco', fg: p.chicha, bg: p.blanco },
  { name: 'Blanco sobre rosa chicha', fg: p.blanco, bg: p.chicha },
  { name: 'Rojo sobre blanco', fg: p.rojo, bg: p.blanco },
  { name: 'Rojo sobre papel', fg: p.rojo, bg: p.papel },
  { name: 'Verde sobre blanco', fg: p.verde, bg: p.blanco },
  { name: 'Blanco sobre verde', fg: p.blanco, bg: p.verde },
]

const HEX = /^#([0-9a-f]{2})([0-9a-f]{2})([0-9a-f]{2})$/i

// relativeLuminance follows WCAG 2.x for an sRGB '#RRGGBB' color.
function relativeLuminance(hex: string): number {
  const m = HEX.exec(hex)
  if (!m) throw new Error(`color inválido: ${JSON.stringify(hex)} (se espera #RRGGBB)`)
  const [r, g, b] = m.slice(1, 4).map((h) => {
    const c = parseInt(h, 16) / 255
    return c <= 0.03928 ? c / 12.92 : ((c + 0.055) / 1.055) ** 2.4
  }) as [number, number, number]
  return 0.2126 * r + 0.7152 * g + 0.0722 * b
}

// contrastRatio is the WCAG 2.x contrast ratio of two '#RRGGBB' colors,
// from 1 to 21, whichever one is lighter.
export function contrastRatio(fg: string, bg: string): number {
  const [hi, lo] = [relativeLuminance(fg), relativeLuminance(bg)].sort((a, b) => b - a) as [number, number]
  return (hi + 0.05) / (lo + 0.05)
}
