import { useOptionalSession } from '../auth/SessionContext'
import { EmptyState, Letrero, Section } from '../shell/Letrero'
import { WhatsAppStatus } from '../whatsapp/WhatsAppStatus'

export function MasPage() {
  const session = useOptionalSession()
  return (
    <>
      <Letrero title="Más" />
      <Section>
        {session && <WhatsAppStatus />}
        <EmptyState>Aquí vas a encontrar los ajustes de tu negocio y tus reportes.</EmptyState>
        {session && (
          <div className="mt-6">
            <div role="alert" className="empty:hidden">
              {session.logoutError && <p className="mb-3 text-rojo">{session.logoutError}</p>}
            </div>
            <button
              type="button"
              onClick={session.logout}
              className="min-h-11 rounded-control border border-borde bg-blanco px-5 font-bold text-anil"
            >
              Cerrar sesión
            </button>
          </div>
        )}
      </Section>
    </>
  )
}
