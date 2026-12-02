// Letrero is the section's painted sign: the one bold element of the app
// (docs/design/identidad-visual.md). Its text stays in sentence case in the
// DOM; Bungee and `uppercase` paint it as a sign.
export function Letrero({ title }: { title: string }) {
  return (
    <header className="bg-amarillo px-4 pt-[calc(1rem+env(safe-area-inset-top))] pb-3 lg:px-8 lg:pt-8 lg:pb-4">
      <h1 className="font-letrero text-2xl text-anil uppercase lg:text-3xl">{title}</h1>
    </header>
  )
}

// Section is the body of a section: one left-aligned reading column.
export function Section({ children }: { children: React.ReactNode }) {
  return <div className="max-w-[40rem] px-4 py-6 lg:px-8">{children}</div>
}

// EmptyState tells what will show up here, or what to do.
export function EmptyState({ children }: { children: React.ReactNode }) {
  return <p className="rounded-hoja bg-blanco px-5 py-6 text-lg text-gris">{children}</p>
}
