import catalogFile from '../../../catalog/plans.json'

// The plans come from catalog/plans.json, the catalog that migration 00013
// of the backend also loads (a backend test fails if they differ). They
// enter the HTML when the landing is built: it needs no backend.

export type Plan = {
  code: string
  name: string
  /** Whole soles per month. */
  monthly_price: number
  /** Counts the owner. */
  included_users: number
  /** Whole soles per month for each user beyond included_users. */
  extra_user_price: number
  /** What the plan adds to the one before it. */
  adds: string[]
}

export type Catalog = { currency: string; plans: Plan[] }

export const CATALOG: Catalog = catalogFile

// checkCatalog throws when the catalog cannot be shown as it is: prices are
// whole soles, a plan has at least one user, and every text has something.
// The build fails instead of publishing a broken price list.
export function checkCatalog(c: Catalog): void {
  const wrong = (plan: Plan | undefined, why: string) => {
    throw new Error(`catálogo inválido${plan ? ` (${plan.code || plan.name || 'sin código'})` : ''}: ${why}`)
  }
  if (c.currency !== 'PEN') wrong(undefined, `moneda ${c.currency}, solo se muestran soles (PEN)`)
  for (const p of c.plans) {
    if (!p.code?.trim() || !p.name?.trim()) wrong(p, 'falta el código o el nombre')
    for (const [field, min] of [
      ['monthly_price', 0],
      ['extra_user_price', 0],
      ['included_users', 1],
    ] as const) {
      const v = p[field]
      if (!Number.isInteger(v) || v < min) wrong(p, `${field} = ${v}: debe ser un entero desde ${min}`)
    }
    if (!Array.isArray(p.adds) || p.adds.some((a) => typeof a !== 'string' || !a.trim())) wrong(p, 'un agregado está vacío')
  }
}

const NBSP = String.fromCharCode(0xa0)
// Like the RAE: 4 digits go together (1500), longer numbers grouped (12,000).
const amount = new Intl.NumberFormat('es-PE', { maximumFractionDigits: 0, useGrouping: 'min2' })

// soles writes an amount the Peruvian way, "S/ 30" or "S/ 12,000", without
// breaking it.
export function soles(n: number): string {
  return `S/${NBSP}${amount.format(n)}`
}

export function users(n: number): string {
  return n === 1 ? '1 usuario' : `${n} usuarios`
}

// list joins items the Spanish way: "a", "a y b", "a, b y c".
export function list(items: string[]): string {
  return items.length <= 1 ? (items[0] ?? '') : `${items.slice(0, -1).join(', ')} y ${items.at(-1)}`
}
