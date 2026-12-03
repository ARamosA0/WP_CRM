import { createContext, useContext, type ReactNode } from 'react'
import type { Profile } from './useSession'

// Session is what the signed-in app knows: who is in, and how to leave.
// logoutError is set when leaving failed for a reason other than an
// already closed session.
export type Session = { profile: Profile; logout: () => void; logoutError?: string | null }

const SessionContext = createContext<Session | null>(null)

export function SessionProvider({ value, children }: { value: Session; children: ReactNode }) {
  return <SessionContext value={value}>{children}</SessionContext>
}

// useOptionalSession returns the session, or null outside RequireAuth (a
// page rendered on its own shows no session-dependent parts).
// eslint-disable-next-line react-refresh/only-export-components
export function useOptionalSession(): Session | null {
  return useContext(SessionContext)
}
