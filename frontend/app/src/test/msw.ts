import { http, HttpResponse } from 'msw'
import { setupServer } from 'msw/node'
import { afterAll, afterEach, beforeAll, expect } from 'vitest'
import type { Profile, SignUpInput } from '../auth/useSession'

// A fake of the API (backend/api/openapi.yaml) for the app's tests. It keeps
// one session, like the cookie would: signing up or in opens it, logging
// out closes it, and /api/auth/me answers from it. A test changes one
// answer with server.use(...); mockApi() undoes that after each test.

// The account the fake knows.
export const LUPITA = { email: 'lupita@example.com', password: 'ñandú-2026' }

export const lupita: Profile = {
  user: { id: '6f1c3b0e-2a4d-4e8f-9b7a-1c2d3e4f5a6b', name: 'Lupita', email: LUPITA.email },
  organization: { id: '0d9e8f7a-6b5c-4d3e-8f2a-1b0c9d8e7f6a', name: 'Zapatería Lupita', business_type: 'zapateria' },
}

// The token of the reset link that still works.
export const RESET_TOKEN = 'token-del-correo'

// apiError answers with the API's uniform error body.
export function apiError(status: number, code: string, message = 'Mensaje del servidor.') {
  return HttpResponse.json({ error: { code, message } }, { status })
}

let session: Profile | null = null

// signIn opens a session in the fake, as if the browser had the cookie.
export function signIn(profile: Profile = lupita) {
  session = profile
}

// The WhatsApp connection of the business in the fake. The code of an
// Embedded Signup that works is SIGNUP_CODE; any other one fails like an
// expired code.
export const SIGNUP_CODE = 'codigo-de-meta'
export const LUPITA_NUMBER = { display_phone_number: '+51 987 654 321', verified_name: 'Zapatería Lupita' }
export const META_SETUP = { app_id: '1000000000000001', config_id: '2000000000000002', graph_version: 'v26.0' }

type Connection = {
  connected: boolean
  display_phone_number?: string
  verified_name?: string
  disconnected?: boolean
  phone_idle?: boolean
}
let whatsapp: Connection = { connected: false }

// connectWhatsApp makes the business in the fake have its number connected.
export function connectWhatsApp() {
  whatsapp = { connected: true, ...LUPITA_NUMBER }
}

// disconnectWhatsApp makes the number of the business one Meta disconnected.
export function disconnectWhatsApp() {
  whatsapp = { connected: true, ...LUPITA_NUMBER, disconnected: true }
}

// idleWhatsApp makes the number one whose phone has gone 10 days without
// sending a message.
export function idleWhatsApp() {
  whatsapp = { connected: true, ...LUPITA_NUMBER, phone_idle: true }
}

const handlers = [
  http.get('/api/auth/me', () =>
    session ? HttpResponse.json(session) : apiError(401, 'auth.required', 'Ingresa para continuar.'),
  ),
  http.post('/api/auth/signup', async ({ request }) => {
    const body = (await request.json()) as SignUpInput
    session = {
      user: { id: lupita.user.id, name: body.owner_name, email: body.email },
      organization: { id: lupita.organization.id, name: body.business_name, business_type: body.business_type },
    }
    return HttpResponse.json(session, { status: 201 })
  }),
  http.post('/api/auth/login', async ({ request }) => {
    const { email, password } = (await request.json()) as { email: string; password: string }
    if (email !== LUPITA.email || password !== LUPITA.password) {
      return apiError(401, 'auth.invalid_credentials')
    }
    session = lupita
    return HttpResponse.json(lupita)
  }),
  http.post('/api/auth/logout', () => {
    if (!session) return apiError(401, 'auth.required')
    session = null
    return new HttpResponse(null, { status: 204 })
  }),
  http.post('/api/auth/password-reset/request', () => new HttpResponse(null, { status: 202 })),
  http.post('/api/auth/password-reset/confirm', async ({ request }) => {
    const { token } = (await request.json()) as { token: string }
    return token === RESET_TOKEN ? new HttpResponse(null, { status: 204 }) : apiError(400, 'auth.reset_invalid')
  }),
  http.get('/api/channels/whatsapp/setup', () =>
    session ? HttpResponse.json(META_SETUP) : apiError(401, 'auth.required'),
  ),
  http.get('/api/channels/whatsapp', () => (session ? HttpResponse.json(whatsapp) : apiError(401, 'auth.required'))),
  http.post('/api/channels/whatsapp/connect', async ({ request }) => {
    if (!session) return apiError(401, 'auth.required')
    const { code } = (await request.json()) as { code: string }
    if (code !== SIGNUP_CODE) {
      return apiError(400, 'channels.connection_failed', 'No pudimos conectar tu WhatsApp. Intenta de nuevo.')
    }
    connectWhatsApp()
    return HttpResponse.json(whatsapp)
  }),
  http.get('/api/conversations', () =>
    session ? HttpResponse.json({ conversations: [] }) : apiError(401, 'auth.required'),
  ),
]

export const server = setupServer(...handlers)

// SentRequest is a request the app made, as the server saw it.
export type SentRequest = { method: string; path: string; contentType: string | null; body: Promise<string> }

const sent: SentRequest[] = []

// sentTo lists the requests the app made to a method and path in this test.
export function sentTo(method: string, path: string): SentRequest[] {
  return sent.filter((r) => r.method === method && r.path === path)
}

// mockApi starts the fake for the test file that calls it. A request with
// no handler fails the test that made it.
export function mockApi() {
  const unhandled: string[] = []
  beforeAll(() => {
    server.events.on('request:start', ({ request }) => {
      const url = new URL(request.url)
      sent.push({
        method: request.method,
        path: url.pathname,
        contentType: request.headers.get('content-type'),
        body: request.clone().text(),
      })
    })
    server.events.on('request:unhandled', ({ request }) => {
      unhandled.push(`${request.method} ${request.url}`)
    })
    // MSW 3 calls onUnhandledRequest onUnhandledFrame.
    server.listen({ onUnhandledFrame: 'error' })
  })
  afterEach(() => {
    server.resetHandlers()
    session = null
    whatsapp = { connected: false }
    sent.length = 0
    expect(unhandled.splice(0), 'peticiones sin handler en el fake de la API').toEqual([])
  })
  afterAll(() => {
    server.events.removeAllListeners()
    server.close()
  })
}

// gate holds a response until the test releases it, to look at the screen
// while a request is in flight.
export function gate() {
  let release!: () => void
  const opened = new Promise<void>((resolve) => {
    release = resolve
  })
  return { opened, release }
}
