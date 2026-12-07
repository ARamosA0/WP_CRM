import type { ReactNode } from 'react'
import { prerender } from 'react-dom/static'
import { CATALOG, checkCatalog, type Catalog } from './catalog'
import { PROVISIONAL } from './site'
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

// appBase is where the app's pages hang from: an http(s) URL without its
// query, hash or trailing slashes, so "/registro" goes after its path.
export function appBase(appUrl: string): string {
  const url = appUrl.trim()
  if (!/^https?:\/\/[^/?#]/i.test(url)) throw new Error(`la URL de la app no es http(s): ${appUrl}`)
  return url.replace(/[?#].*$/s, '').replace(/\/+$/, '')
}

export async function renderPage(path: string, options: RenderOptions): Promise<string> {
  const page = PAGES.find((p) => p.path === path)
  if (!page) throw new Error(`no hay una página ${path}`)
  const catalog = options.catalog ?? CATALOG
  checkCatalog(catalog)
  const o = { ...options, appUrl: appBase(options.appUrl), catalog }
  const { prelude } = await prerender(
    <Document title={page.title} description={page.description} cssHref={o.cssHref} path={page.path}>
      {page.body(o)}
    </Document>,
  )
  const html = await new Response(prelude).text()
  return html.startsWith('<!DOCTYPE html>') ? html : `<!DOCTYPE html>${html}`
}


// findPlaceholders lists what still keeps a page from being published: the
// data still missing ("[RUC]"…) and the provisional notice. It reads the
// page's text, not its tags, so a class like text-[2.5rem] is not one.
export function findPlaceholders(html: string): string[] {
  const text = html
    .replace(/<!--[\s\S]*?-->/g, '')
    .replace(/<(style|title)[\s\S]*?<\/\1>/gi, '')
    .replace(/<[^>]*>/g, ' ')
  const found: string[] = [...(text.match(/\[[^[\]\n]{1,120}\]/g) ?? [])]
  if (text.includes(PROVISIONAL)) found.push(PROVISIONAL)
  return [...new Set(found)]
}
