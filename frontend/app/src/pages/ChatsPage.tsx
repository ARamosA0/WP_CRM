import { Link } from 'react-router'
import { useOptionalSession } from '../auth/SessionContext'
import { contactName, typeLabel, useConversations, when, type Conversation } from '../chats/api'
import { EmptyState, Letrero, Section } from '../shell/Letrero'
import { useConnection } from '../whatsapp/api'

const NOT_CONNECTED = 'Cuando conectes tu WhatsApp, tus conversaciones aparecerán aquí.'

export function ChatsPage() {
  const session = useOptionalSession()
  return (
    <>
      <Letrero title="Chats" />
      <Section>{session ? <ChatsBody /> : <EmptyState>{NOT_CONNECTED}</EmptyState>}</Section>
    </>
  )
}

function ChatsBody() {
  // Asks again every 15 s, so a failed check (the signal drops for a
  // moment) or a connection made from another device shows up on its own.
  const connection = useConnection({ poll: true })
  const connected = connection.data?.connected === true
  const conversations = useConversations(connected)

  if (connection.isPending) return null
  if (!connection.data) {
    return (
      <p role="alert" className="text-rojo">
        No pudimos revisar tu WhatsApp. Revisa tu conexión; lo intentamos de nuevo en unos segundos.
      </p>
    )
  }
  if (!connected) {
    return (
      <>
        <EmptyState>{NOT_CONNECTED}</EmptyState>
        <Link
          to="/mas/whatsapp"
          className="mt-4 inline-flex min-h-12 items-center rounded-control bg-anil px-5 text-base font-bold text-blanco"
        >
          Conectar WhatsApp
        </Link>
      </>
    )
  }
  if (conversations.isPending) return <p className="text-gris">Cargando tus chats…</p>
  if (conversations.isError) {
    return (
      <p role="alert" className="text-rojo">
        No pudimos cargar tus chats. Revisa tu conexión; lo intentamos de nuevo en unos segundos.
      </p>
    )
  }
  if (conversations.data.length === 0) {
    return <EmptyState>Todavía nadie te escribe. Los mensajes nuevos aparecen aquí solos.</EmptyState>
  }
  return (
    <ul aria-label="Conversaciones" className="divide-y divide-borde/30 overflow-hidden rounded-hoja bg-blanco">
      {conversations.data.map((c) => (
        <ConversationRow key={c.id} conversation={c} />
      ))}
    </ul>
  )
}

function ConversationRow({ conversation: c }: { conversation: Conversation }) {
  const label = typeLabel(c.last_message.type)
  const preview = label ? (c.last_message.text ? `${label}: ${c.last_message.text}` : label) : c.last_message.text
  return (
    <li>
      <Link
        to={`/chats/${c.id}`}
        className="grid min-h-16 grid-cols-[1fr_auto] items-baseline gap-x-3 px-5 py-3 hover:bg-anil-suave"
      >
        <span className="truncate font-bold">{contactName(c)}</span>
        <time dateTime={c.last_message.sent_at} className="text-sm text-gris">
          {when(c.last_message.sent_at)}
        </time>
        <span className={`col-span-2 truncate ${label ? 'text-gris' : ''}`}>{preview}</span>
      </Link>
    </li>
  )
}
