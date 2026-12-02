import { EmptyState, Letrero, Section } from '../shell/Letrero'

export function MasPage() {
  return (
    <>
      <Letrero title="Más" />
      <Section>
        <EmptyState>Aquí vas a encontrar los ajustes de tu negocio y tus reportes.</EmptyState>
      </Section>
    </>
  )
}
