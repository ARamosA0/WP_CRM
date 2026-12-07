import type { ReactNode } from 'react'
import { prerender } from 'react-dom/static'
import { CATALOG, type Catalog } from './catalog'
import { Document } from './Layout'
import { Home } from './pages/Home'
import { DataDeletion, Privacy, Terms } from './pages/Legal'

// renderPage turns each page into the HTML the browser gets, when the
// landing is built (scripts/prerender.mjs). No JavaScript goes with it.

export type RenderOptions = {
  /** Where the app runs, for "Crear cuenta gratis" and "Ingresar". */
  appUrl: string
  /** The built stylesheet. */
  cssHref: string
  catalog?: Catalog
}

type Page = {
  path: string
  title: string
  description: string
  body: (o: Required<RenderOptions>) => ReactNode
}

export const PAGES: Page[] = [
  {
    path: '/',
    title: 'NIMBRA: el CRM de WhatsApp para tu negocio',
    description:
      'NIMBRA junta los mensajes de tu WhatsApp Business, te dice a quién contestar y a quién darle seguimiento, y te muestra cuánto vendes. Empieza gratis.',
    body: (o) => <Home appUrl={o.appUrl} catalog={o.catalog} />,
  },
  {
    path: '/privacidad',
    title: 'Política de privacidad | NIMBRA',
    description: 'Qué datos trata NIMBRA, para qué, con quién los comparte y cómo ejercer tus derechos (Ley 29733).',
    body: () => <Privacy />,
  },
  {
    path: '/terminos',
    title: 'Términos y condiciones | NIMBRA',
    description: 'Las condiciones para usar NIMBRA, el CRM de WhatsApp para negocios de barrio.',
    body: () => <Terms />,
  },
  {
    path: '/eliminacion-de-datos',
    title: 'Eliminación de datos | NIMBRA',
    description: 'Cómo borrar tu cuenta de NIMBRA y los datos de tu negocio, o los datos de un cliente.',
    body: () => <DataDeletion />,
  },
]

export async function renderPage(path: string, options: RenderOptions): Promise<string> {
  const page = PAGES.find((p) => p.path === path)
  if (!page) throw new Error(`no hay una página ${path}`)
  const o = { ...options, appUrl: options.appUrl.replace(/\/+$/, ''), catalog: options.catalog ?? CATALOG }
  const { prelude } = await prerender(
    <Document title={page.title} description={page.description} cssHref={o.cssHref}>
      {page.body(o)}
    </Document>,
  )
  const html = await new Response(prelude).text()
  return html.startsWith('<!DOCTYPE html>') ? html : `<!DOCTYPE html>${html}`
}

// findPlaceholders lists the data still missing in a page ("[RUC]"…): a
// page with any cannot be published.
export function findPlaceholders(html: string): string[] {
  return [...new Set(html.match(/\[[A-ZÁÉÍÓÚÑ][^\]<\n]{0,40}\]/g) ?? [])]
}
