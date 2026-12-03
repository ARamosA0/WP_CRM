import { useQueryClient } from '@tanstack/react-query'
import type { ReactNode } from 'react'
import { Navigate, useNavigate } from 'react-router'
import { messageFor } from './messages'
import { SessionProvider } from './SessionContext'
import { meKey, useLogout, useMe } from './useSession'

// RequireAuth shows children only with a session. While it asks /me it
// shows nothing of the app; without a session (401) it replaces the page
// with /ingresar; if it cannot ask, it says so and offers to retry.
export function RequireAuth({ children }: { children: ReactNode }) {
  const me = useMe()
  const logout = useLogout()
  const navigate = useNavigate()
  const queryClient = useQueryClient()

  if (me.isPending) return <div aria-busy="true" className="min-h-dvh" />

  if (me.isError) {
    if (me.error.status === 401) return <Navigate to="/ingresar" replace />
    return (
      <div className="grid min-h-dvh place-items-center px-4">
        <div className="max-w-md rounded-hoja bg-blanco p-6">
          <div role="alert">
            <p className="text-lg">{messageFor(me.error.code)}</p>
          </div>
          <button
            type="button"
            onClick={() => void me.refetch()}
            className="mt-4 min-h-11 rounded-control bg-anil px-5 font-bold text-blanco"
          >
            Reintentar
          </button>
        </div>
      </div>
    )
  }

  // Leaving first goes to /ingresar, so nothing on screen keeps asking for
  // the session, and then forgets it.
  const leave = () => {
    navigate('/ingresar', { replace: true })
    queryClient.removeQueries({ queryKey: meKey })
  }
  const session = {
    profile: me.data,
    logout: () =>
      logout.mutate(undefined, {
        onSuccess: leave,
        onError: (err) => {
          if (err.status === 401) leave()
        },
      }),
    logoutError: logout.error && logout.error.status !== 401 ? messageFor(logout.error.code) : null,
  }
  return <SessionProvider value={session}>{children}</SessionProvider>
}
