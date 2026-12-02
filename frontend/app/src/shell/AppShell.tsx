import { NavLink } from 'react-router'
import { Icon } from './icons'
import { NAV_ITEMS } from './NavItems'

// AppShell is the frame of the signed-in app: one "Principal" navigation
// that is a bottom bar below 1024 px and a side menu from 1024 px (CSS
// only), and the section in <main>.
export function AppShell({ children }: { children: React.ReactNode }) {
  return (
    <div className="min-h-dvh lg:grid lg:grid-cols-[16rem_1fr]">
      <nav
        aria-label="Principal"
        className="fixed inset-x-0 bottom-0 z-10 border-t border-borde/40 bg-blanco pb-[env(safe-area-inset-bottom)] lg:sticky lg:top-0 lg:h-dvh lg:border-t-0 lg:border-r lg:px-4 lg:pb-0"
      >
        {/* Same metrics as the Letrero, so the brand sits on its baseline;
            no yellow here: the section's sign is the only one. */}
        <p className="hidden px-4 pt-8 pb-4 font-letrero text-3xl text-anil uppercase lg:block">Casero</p>
        <ul className="mx-auto grid max-w-xl grid-cols-4 lg:mx-0 lg:flex lg:flex-col lg:gap-1">
          {NAV_ITEMS.map((item) => (
            <li key={item.to}>
              <NavLink
                to={item.to}
                className={({ isActive }) =>
                  [
                    'relative flex min-h-16 flex-col items-center justify-center gap-0.5 text-sm',
                    'lg:min-h-11 lg:flex-row lg:justify-start lg:gap-3 lg:rounded-full lg:px-4 lg:text-base',
                    // Phone: a yellow tab over the active item. PC: a soft pill.
                    "before:absolute before:inset-x-5 before:top-0 before:h-1 before:rounded-b-full before:content-[''] lg:before:hidden",
                    isActive
                      ? 'font-bold text-anil before:bg-amarillo lg:bg-anil-suave'
                      : 'text-gris before:bg-transparent hover:text-anil',
                  ].join(' ')
                }
              >
                <Icon name={item.icon} className="size-6 shrink-0" />
                <span>{item.label}</span>
              </NavLink>
            </li>
          ))}
        </ul>
      </nav>
      <main className="pb-[calc(4rem+env(safe-area-inset-bottom))] lg:pb-0">{children}</main>
    </div>
  )
}
