import { EmptyState, Letrero, Section } from '../shell/Letrero'

export function ChatsPage() {
  return (
    <>
      <Letrero title="Chats" />
      <Section>
        <EmptyState>Cuando conectes tu WhatsApp, tus conversaciones aparecerán aquí.</EmptyState>
      </Section>
    </>
  )
}
