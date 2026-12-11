import { useEffect, useState } from 'react'
import { Link, useLocation } from 'react-router'
import { useConnection } from './api'

// ConnectionNotice is the strip on top of every screen while the WhatsApp
// of the business needs the owner: rosa chicha when Meta disconnected it
// (it cannot wait, and it stays in view), añil suave when the phone has
// gone 10 days without sending a message. On the page that reconnects it,
// the page says it instead.
export function ConnectionNotice() {
  const { data } = useConnection({ watch: true })
  const { pathname } = useLocation()
  const [strip, setStrip] = useState<HTMLElement | null>(null)
  const fixed = useFitsOnTop(strip)
  if (data?.disconnected) {
    if (isReconnectPage(pathname)) return null
    return (
      <div ref={setStrip} role="alert" className={`${fixed ? 'sticky top-0' : 'relative'} z-20 bg-chicha text-blanco`}>
        <div className="flex flex-wrap items-center gap-x-5 gap-y-3 px-4 pt-[calc(0.75rem+env(safe-area-inset-top))] pb-3 lg:px-8 lg:pt-3">
          <p className="min-w-0 flex-[1_1_15rem]">
            <b className="block text-lg">Tu WhatsApp se desconectó.</b>
            Los mensajes de tus clientes no llegan a NIMBRA.
          </p>
          <Link
            to="/mas/whatsapp"
            className="inline-flex min-h-11 shrink-0 items-center rounded-control bg-blanco px-5 font-bold text-chicha"
          >
            Reconectar
          </Link>
        </div>
      </div>
    )
  }
  if (data?.phone_idle) {
    return (
      <div role="status" aria-label="Aviso de WhatsApp" className="bg-anil-suave">
        <p className="max-w-[48rem] px-4 pt-[calc(0.75rem+env(safe-area-inset-top))] pb-3 lg:px-8 lg:pt-3">
          <b className="block">Abre WhatsApp en tu celular para no desconectarte.</b>
          Si WhatsApp Business pasa unos 14 días sin abrirse, Meta desconecta tu número de NIMBRA.
        </p>
      </div>
    )
  }
  return null
}

// isReconnectPage reports whether pathname is /mas/whatsapp, written as the
// router matches it: any case, with or without a trailing slash.
function isReconnectPage(pathname: string) {
  return pathname.replace(/\/+$/, '').toLowerCase() === '/mas/whatsapp'
}

// A fixed strip may take at most this share of the screen: with large text
// or a phone on its side, a taller one would leave, with the bottom bar,
// too little to read, so it scrolls with the page instead.
const MAX_FIXED_SHARE = 0.3

// useFitsOnTop reports whether el fits fixed on top of the screen. While it
// does, the page keeps its height free when it scrolls an element into
// view, so the focus never ends under it (WCAG 2.4.11).
function useFitsOnTop(el: HTMLElement | null) {
  const [fits, setFits] = useState(true)
  useEffect(() => {
    if (!el) return
    const root = document.documentElement
    const check = () => {
      const height = el.offsetHeight
      const ok = height <= window.innerHeight * MAX_FIXED_SHARE
      setFits(ok)
      // The extra 8 px fit the 3 px focus ring and its 2 px offset.
      root.style.setProperty('--connection-notice-height', ok ? `${height + 8}px` : '0px')
    }
    check()
    const observer = typeof ResizeObserver === 'undefined' ? null : new ResizeObserver(check)
    observer?.observe(el)
    window.addEventListener('resize', check)
    return () => {
      observer?.disconnect()
      window.removeEventListener('resize', check)
      root.style.removeProperty('--connection-notice-height')
    }
  }, [el])
  return fits
}
