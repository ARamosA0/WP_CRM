import type { ReactNode } from 'react'
import { TAGLINE, WHATSAPP_URL } from './site'

// Document is the whole HTML page. It carries no script: the landing is
// read as it comes, by a person, a search engine or Meta's review.
export function Document(props: {
  title: string
  description: string
  cssHref: string
  /** The page's own address: /privacidad.html serves the same page. */
  path: string
  children: ReactNode
}) {
  return (
    <html lang="es-PE">
      <head>
        <meta charSet="utf-8" />
        <meta name="viewport" content="width=device-width, initial-scale=1" />
        <title>{props.title}</title>
        <meta name="description" content={props.description} />
        <meta name="theme-color" content="#FFC629" />
        <meta property="og:title" content={props.title} />
        <meta property="og:description" content={props.description} />
        <meta property="og:type" content="website" />
        <meta property="og:locale" content="es_PE" />
        <link rel="canonical" href={props.path} />
        <link rel="icon" type="image/png" href="/favicon.png" />
        <link rel="stylesheet" href={props.cssHref} />
      </head>
      <body className="min-h-dvh bg-papel text-tinta">{props.children}</body>
    </html>
  )
}

// Brand is the logo and the name, as painted on the sign.
export function Brand({ size }: { size: 'big' | 'small' }) {
  return (
    <a href="/" className="inline-flex min-h-11 items-center gap-3 rounded-letrero text-anil">
      <img
        src="/nimbra-192.png"
        alt=""
        width={size === 'big' ? 72 : 40}
        height={size === 'big' ? 72 : 40}
        className={size === 'big' ? 'size-14 sm:size-18' : 'size-10'}
      />
      {/* The big name follows the screen's width, not the text size: it is
          the logotype, and it must fit on a 320 px phone at 200 % text. */}
      <span className={`font-letrero leading-none ${size === 'big' ? 'text-[min(12vw,5.5rem)]' : 'text-2xl'}`}>
        NIMBRA
      </span>
    </a>
  )
}

// SmallSign is the header of the inner pages: the brand on the sign.
export function SmallSign() {
  return (
    <header className="bg-amarillo">
      <div className="mx-auto flex max-w-6xl flex-wrap items-center justify-between gap-x-6 gap-y-2 px-5 py-3">
        <Brand size="small" />
        <p className="font-bold">{TAGLINE}</p>
      </div>
    </header>
  )
}

// Plate is the small sign over a section, like the ones that name each
// screen of the app. Bungee only lives on signs.
export function Plate({ id, children }: { id?: string; children: ReactNode }) {
  return (
    <h2
      id={id}
      className="inline-block rounded-letrero bg-amarillo px-3 py-1 font-letrero text-2xl leading-tight text-anil uppercase lg:text-3xl"
    >
      {children}
    </h2>
  )
}

export function Footer() {
  return (
    <footer className="mt-20 bg-blanco">
      <div className="mx-auto grid max-w-6xl gap-6 px-5 py-10 sm:grid-cols-[1fr_auto] sm:items-end">
        <div>
          <p className="font-letrero text-xl text-anil">NIMBRA</p>
          <p className="text-gris">{TAGLINE} El CRM de WhatsApp para negocios de barrio en Perú.</p>
          <p className="mt-3">
            <a href={WHATSAPP_URL} className="inline-flex min-h-11 items-center font-bold text-anil underline underline-offset-4">
              Escríbenos por WhatsApp
            </a>
          </p>
        </div>
        <nav aria-label="Páginas legales">
          <ul className="grid gap-1 sm:text-right">
            <li>
              <a href="/privacidad" className="inline-flex min-h-11 items-center text-anil underline underline-offset-4">
                Política de privacidad
              </a>
            </li>
            <li>
              <a href="/terminos" className="inline-flex min-h-11 items-center text-anil underline underline-offset-4">
                Términos y condiciones
              </a>
            </li>
            <li>
              <a href="/eliminacion-de-datos" className="inline-flex min-h-11 items-center text-anil underline underline-offset-4">
                Eliminación de datos
              </a>
            </li>
          </ul>
        </nav>
      </div>
    </footer>
  )
}
