import { useQuery } from '@tanstack/react-query'
import { api, ApiError } from '../api/client'

// Chats of the business (backend/api/openapi.yaml). While Chats is on
// screen the app asks again every 5 s, so new messages show up on their
// own; TanStack Query stops asking while the tab is hidden.

export const POLL_MS = 5_000

export type Message = {
  id: string
  direction: 'in' | 'out'
  type: string
  text: string
  sent_at: string
}

export type Conversation = {
  id: string
  contact_name: string
  contact_phone?: string
  last_message: Message
}

export function useConversations(enabled: boolean) {
  return useQuery({
    queryKey: ['conversations'],
    queryFn: () => api<{ conversations: Conversation[] }>('/api/conversations'),
    select: (d) => d.conversations,
    refetchInterval: POLL_MS,
    enabled,
  })
}

export function useMessages(id: string) {
  return useQuery({
    queryKey: ['conversations', id, 'messages'],
    queryFn: () => api<{ messages: Message[] }>(`/api/conversations/${encodeURIComponent(id)}/messages`),
    select: (d) => d.messages,
    // A failed poll (the signal drops for a moment) is tried again on the
    // next one; only a conversation that does not exist stops it.
    refetchInterval: (q) => (isNotFound(q.state.error) ? false : POLL_MS),
  })
}

export function isNotFound(err: unknown): boolean {
  return err instanceof ApiError && err.code === 'conversation.not_found'
}

// TYPE_LABELS says what a message that is not text is.
const TYPE_LABELS: Record<string, string> = {
  image: 'Foto',
  audio: 'Audio',
  video: 'Video',
  document: 'Documento',
  sticker: 'Sticker',
  location: 'Ubicación',
  contacts: 'Contacto',
  reaction: 'Reacción',
}

// typeLabel is the label of a message's type, or null for a text.
export function typeLabel(type: string): string | null {
  if (type === 'text') return null
  return TYPE_LABELS[type] ?? 'Mensaje que NIMBRA aún no muestra'
}

// contactName is how a person shows: the profile name, else the phone.
export function contactName(c: Pick<Conversation, 'contact_name' | 'contact_phone'>): string {
  return c.contact_name || (c.contact_phone ? `+${c.contact_phone}` : 'Sin nombre')
}

const timeFormat = new Intl.DateTimeFormat('es-PE', { hour: 'numeric', minute: '2-digit' })
const dayFormat = new Intl.DateTimeFormat('es-PE', { day: 'numeric', month: 'short' })

// when is the time of a message for a list: the hour if today, else the day.
export function when(iso: string, now = new Date()): string {
  const d = new Date(iso)
  return d.toDateString() === now.toDateString() ? timeFormat.format(d) : dayFormat.format(d)
}

export function hour(iso: string): string {
  return timeFormat.format(new Date(iso))
}
