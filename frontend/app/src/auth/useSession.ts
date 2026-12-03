import { useMutation, useQuery, useQueryClient, type UseMutationResult, type UseQueryResult } from '@tanstack/react-query'
import { api, type ApiError } from '../api/client'

export type Profile = {
  user: { id: string; name: string; email: string }
  organization: { id: string; name: string; business_type: string }
}

export type SignUpInput = {
  business_name: string
  business_type: string
  owner_name: string
  email: string
  password: string
}
export type LoginInput = { email: string; password: string }
export type ResetRequestInput = { email: string }
export type ResetConfirmInput = { token: string; password: string }

export const meKey = ['me'] as const

// 'always': without a connection the request is tried and fails at once,
// so the screen says "No hay conexión" instead of waiting in silence (by
// default TanStack Query pauses it while the browser is offline, and sends
// it on its own later).
const networkMode = 'always'

// useMe asks the API who holds the session.
export function useMe(): UseQueryResult<Profile, ApiError> {
  return useQuery<Profile, ApiError>({ queryKey: meKey, queryFn: () => api<Profile>('/api/auth/me') })
}

// useSignUp and useLogin keep the profile they get back, so the app shows
// it without asking /me again.
export function useSignUp(): UseMutationResult<Profile, ApiError, SignUpInput> {
  const queryClient = useQueryClient()
  return useMutation<Profile, ApiError, SignUpInput>({
    networkMode,
    mutationFn: (input) => api<Profile>('/api/auth/signup', { method: 'POST', body: input }),
    onSuccess: (profile) => queryClient.setQueryData(meKey, profile),
  })
}

export function useLogin(): UseMutationResult<Profile, ApiError, LoginInput> {
  const queryClient = useQueryClient()
  return useMutation<Profile, ApiError, LoginInput>({
    networkMode,
    mutationFn: (input) => api<Profile>('/api/auth/login', { method: 'POST', body: input }),
    onSuccess: (profile) => queryClient.setQueryData(meKey, profile),
  })
}

export function useLogout(): UseMutationResult<void, ApiError, void> {
  return useMutation<void, ApiError, void>({
    networkMode,
    mutationFn: () => api<void>('/api/auth/logout', { method: 'POST' }),
  })
}

export function useRequestReset(): UseMutationResult<void, ApiError, ResetRequestInput> {
  return useMutation<void, ApiError, ResetRequestInput>({
    networkMode,
    mutationFn: (input) => api<void>('/api/auth/password-reset/request', { method: 'POST', body: input }),
  })
}

export function useConfirmReset(): UseMutationResult<void, ApiError, ResetConfirmInput> {
  return useMutation<void, ApiError, ResetConfirmInput>({
    networkMode,
    mutationFn: (input) => api<void>('/api/auth/password-reset/confirm', { method: 'POST', body: input }),
  })
}
