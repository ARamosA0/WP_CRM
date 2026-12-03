import { EmptyState, Letrero, Section } from '../shell/Letrero'

export function ClientesPage() {
  return (
    <>
      <Letrero title="Clientes" />
      <Section>
        <EmptyState>Cada persona que te escriba se convertirá en un cliente.</EmptyState>
      </Section>
    </>
  )
}
