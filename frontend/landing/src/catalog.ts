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

const NBSP = String.fromCharCode(0xa0)

// soles writes an amount the Peruvian way, "S/ 30", without breaking it.
export function soles(amount: number): string {
  return `S/${NBSP}${amount}`
}

export function users(n: number): string {
  return n === 1 ? '1 usuario' : `${n} usuarios`
}
