import type { NavIcon } from './NavItems'

// Four simple stroke icons for the navigation. They are decorative: the
// link's text names the section, so they carry aria-hidden and no title.
const paths: Record<NavIcon, React.ReactNode> = {
  // Hoy: a sun rising over the counter.
  hoy: (
    <>
      <path d="M4 18h16" />
      <path d="M7.5 18a4.5 4.5 0 0 1 9 0" />
      <path d="M12 6.5V9M5.6 9.6l1.8 1.8M18.4 9.6l-1.8 1.8" />
    </>
  ),
  // Chats: a speech bubble.
  chats: <path d="M5 5.5h14a1.5 1.5 0 0 1 1.5 1.5v8a1.5 1.5 0 0 1-1.5 1.5h-8l-4 3.5v-3.5H5A1.5 1.5 0 0 1 3.5 15V7A1.5 1.5 0 0 1 5 5.5z" />,
  // Clientes: two people.
  clientes: (
    <>
      <circle cx="9" cy="9" r="3" />
      <path d="M3.5 19a5.5 5.5 0 0 1 11 0" />
      <path d="M15.5 6.4a3 3 0 0 1 0 5.2M17.5 14.2a5.5 5.5 0 0 1 3 4.8" />
    </>
  ),
  // Más: three dots.
  mas: (
    <>
      <circle cx="6" cy="12" r="1.25" />
      <circle cx="12" cy="12" r="1.25" />
      <circle cx="18" cy="12" r="1.25" />
    </>
  ),
}

export function Icon({ name, className }: { name: NavIcon; className?: string }) {
  return (
    <svg
      aria-hidden="true"
      viewBox="0 0 24 24"
      fill="none"
      stroke="currentColor"
      strokeWidth="1.8"
      strokeLinecap="round"
      strokeLinejoin="round"
      className={className}
    >
      {paths[name]}
    </svg>
  )
}
