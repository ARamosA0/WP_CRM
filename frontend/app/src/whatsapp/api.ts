import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { api, ApiError } from '../api/client'

// The WhatsApp connection of the business (backend/api/openapi.yaml).

export type Connection = {
  connected: boolean
  display_phone_number?: string
  verified_name?: string
  /** Meta disconnected the number: it is reconnected with Embedded Signup. */
  disconnected?: boolean
  /** The phone has gone 10 days without sending a message. */
  phone_idle?: boolean
}

export type MetaSetup = { app_id: string; config_id: string; graph_version: string }

export type ConnectInput = { code: string; waba_id: string; phone_number_id?: string }

export const connectionKey = ['whatsapp', 'connection'] as const

// useConnection reads whether the business has its number connected. Hoy
// asks again every 15 s while it is on screen, so it notices a connection
// made from another device. The notices of the connection (watch) ask
// every minute and when the owner comes back to the app, as after opening
// WhatsApp on the phone.
export function useConnection(options: { poll?: boolean; watch?: boolean } = {}) {
  return useQuery({
    queryKey: connectionKey,
    queryFn: () => api<Connection>('/api/channels/whatsapp'),
    refetchInterval: options.poll ? 15_000 : options.watch ? 60_000 : false,
    refetchOnWindowFocus: options.watch ? 'always' : false,
  })
}

export function fetchSetup() {
  return api<MetaSetup>('/api/channels/whatsapp/setup')
}

// useConnect sends the result of Embedded Signup to the API, which
// connects the number.
export function useConnect() {
  const queryClient = useQueryClient()
  return useMutation({
    mutationFn: (input: ConnectInput) => api<Connection>('/api/channels/whatsapp/connect', { method: 'POST', body: input }),
    onSuccess: (connection) => queryClient.setQueryData(connectionKey, connection),
    // Meta, or another owner, connected the number meanwhile: what the page
    // shows is old, and the connection as it is now replaces it.
    onError: (err) =>
      isAlreadyConnected(err) ? queryClient.invalidateQueries({ queryKey: connectionKey }) : undefined,
  })
}

/** The business already had its number connected when it tried to connect one. */
export function isAlreadyConnected(err: unknown) {
  return err instanceof ApiError && err.code === 'channels.already_connected'
}
