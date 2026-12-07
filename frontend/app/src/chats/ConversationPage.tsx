import { Link, useParams } from 'react-router'
import { ApiError } from '../api/client'
import { Letrero, Section } from '../shell/Letrero'
import { contactName, hour, isNotFound, typeLabel, useConversations, useMessages, type Message } from './api'

// ConversationPage shows the messages of one conversation, oldest first.
// It asks again every 5 s while on screen.
export function ConversationPage() {
  const { id = '' } = useParams()
  const messages = useMessages(id)
  // The list (cached from Chats) names the person.
  const conversation = useConversations(true).data?.find((c) => c.id === id)

  return (
    <>
      <Letrero title="Chats" />
      <Section>
        <Link to="/chats" className="inline-flex min-h-11 items-center font-bold text-anil">
          Volver a Chats
        </Link>
        {conversation && (
          <div className="mt-2 mb-4">
            <h2 className="text-xl font-bold wrap-anywhere">{contactName(conversation)}</h2>
            {conversation.contact_name && conversation.contact_phone && (
              <p className="text-gris">+{conversation.contact_phone}</p>
            )}
          </div>
        )}
        {/* A failed poll keeps the messages already on screen; the next
            poll tries again. */}
        <div role="alert" className="empty:hidden">
          {messages.isError && (
            <p className="mt-4 text-rojo">
              {isNotFound(messages.error) && messages.error instanceof ApiError
                ? messages.error.message
                : 'No pudimos actualizar los mensajes. Revisa tu conexión; lo intentamos de nuevo en unos segundos.'}
            </p>
          )}
        </div>
        {messages.isPending && <p className="text-gris">Cargando los mensajes…</p>}
        {messages.data && !isNotFound(messages.error) && (
          <ol aria-label="Mensajes" className="grid gap-2">
            {messages.data.map((m) => (
              <Bubble key={m.id} message={m} />
            ))}
          </ol>
        )}
      </Section>
    </>
  )
}

function Bubble({ message: m }: { message: Message }) {
  const label = typeLabel(m.type)
  const incoming = m.direction === 'in'
  return (
    <li
      className={`max-w-[85%] rounded-hoja px-4 py-2 ${incoming ? 'justify-self-start bg-blanco' : 'justify-self-end bg-anil-suave'}`}
    >
      {label && <p className="font-bold text-anil">{label}</p>}
      {m.text && <p className="whitespace-pre-wrap wrap-anywhere">{m.text}</p>}
      <time dateTime={m.sent_at} className="block text-right text-sm text-gris">
        {hour(m.sent_at)}
      </time>
    </li>
  )
}
