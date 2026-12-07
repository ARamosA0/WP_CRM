import { useOptionalSession } from '../auth/SessionContext'
import { EmptyState, Letrero, Section } from '../shell/Letrero'
import { ConnectInvite } from '../whatsapp/WhatsAppStatus'

export function HoyPage() {
  const session = useOptionalSession()
  return (
    <>
      <Letrero title="Hoy" />
      <Section>
        {session && (
          <div className="mb-5">
            <p className="text-lg font-bold wrap-anywhere">Hola, {session.profile.user.name}</p>
            <p className="text-gris wrap-anywhere">{session.profile.organization.name}</p>
          </div>
        )}
        {session && <ConnectInvite />}
        <EmptyState>Aquí verás a quién contestar y a quién dar seguimiento.</EmptyState>
      </Section>
    </>
  )
}
