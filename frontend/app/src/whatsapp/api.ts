import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { api } from '../api/client'

// The WhatsApp connection of the business (backend/api/openapi.yaml).

export type Connection = {
  connected: boolean
  display_phone_number?: string
  verified_name?: string
}

export type MetaSetup = { app_id: string; config_id: string; graph_version: string }

export type ConnectInput = { code: string; waba_id: string; phone_number_id?: string }

export const connectionKey = ['whatsapp', 'connection'] as const

// useConnection reads whether the business has its number connected. Hoy
// asks again every 15 s while it is on screen, so it notices a connection
// made from another device.
export function useConnection(options: { poll?: boolean } = {}) {
  return useQuery({
    queryKey: connectionKey,
    queryFn: () => api<Connection>('/api/channels/whatsapp'),
    refetchInterval: options.poll ? 15_000 : false,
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
  })
}
