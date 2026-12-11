import { Link } from 'react-router'
import { useConnection } from './api'

const link = 'inline-flex min-h-12 items-center rounded-control bg-anil px-5 text-base font-bold text-blanco'

// ConnectInvite is the invitation of Hoy while the business has no number
// connected. Hoy polls the connection every 15 s while on screen.
export function ConnectInvite() {
  const { data } = useConnection({ poll: true })
  if (!data || data.connected) return null
  return (
    <div className="mb-5 rounded-hoja bg-blanco px-5 py-6">
      <p className="text-lg font-bold">Conecta tu WhatsApp</p>
      <p className="mt-1 text-gris">
        Así los mensajes de tus clientes llegan a Chats. Sigues usando WhatsApp en tu celular como siempre.
      </p>
      <Link to="/mas/whatsapp" className={`${link} mt-4`}>
        Conectar WhatsApp
      </Link>
    </div>
  )
}

// WhatsAppStatus is the WhatsApp row of Más: the connected number, or the
// way to connect one.
export function WhatsAppStatus() {
  const { data } = useConnection()
  if (!data) return null
  return (
    <div className="mb-5 rounded-hoja bg-blanco px-5 py-6">
      {data.disconnected ? (
        <>
          <p className="font-bold text-chicha">WhatsApp desconectado</p>
          <p className="mt-1 text-lg font-bold">{data.display_phone_number}</p>
          <p className="mt-1 text-gris">Los mensajes de tus clientes no llegan a NIMBRA hasta que lo reconectes.</p>
          <Link to="/mas/whatsapp" className={`${link} mt-4`}>
            Reconectar
          </Link>
        </>
      ) : data.connected ? (
        <>
          <p className="font-bold text-verde">WhatsApp conectado</p>
          <p className="mt-1 text-lg font-bold">{data.display_phone_number}</p>
          {data.verified_name && <p className="text-gris wrap-anywhere">{data.verified_name}</p>}
        </>
      ) : (
        <>
          <p className="text-lg font-bold">WhatsApp</p>
          <p className="mt-1 text-gris">Todavía no conectas tu número.</p>
          <Link to="/mas/whatsapp" className={`${link} mt-4`}>
            Conectar WhatsApp
          </Link>
        </>
      )}
    </div>
  )
}
