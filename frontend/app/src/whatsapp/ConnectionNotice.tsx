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
  if (data?.disconnected) {
    if (pathname === '/mas/whatsapp') return null
    return (
      <div role="alert" className="sticky top-0 z-20 bg-chicha text-blanco">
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
