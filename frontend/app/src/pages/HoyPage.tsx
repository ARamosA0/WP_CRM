import { EmptyState, Letrero, Section } from '../shell/Letrero'

export function HoyPage() {
  return (
    <>
      <Letrero title="Hoy" />
      <Section>
        <EmptyState>Aquí verás a quién contestar y a quién dar seguimiento.</EmptyState>
      </Section>
    </>
  )
}
