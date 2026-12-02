import { http, HttpResponse } from 'msw'
import { afterEach, expect, test, vi } from 'vitest'
import type { Profile } from '../auth/useSession'
import { lupita, mockApi, server, sentTo } from '../test/msw'
import { api, ApiError } from './client'

mockApi()

afterEach(() => {
  vi.restoreAllMocks()
})

const JSON_TYPE = /^application\/json(;|$)/i

// spyFetch spies on fetch without changing it and returns, for each call,
// the URL and the Request that fetch would build from its arguments.
function spyFetch() {
  const spy = vi.spyOn(globalThis, 'fetch')
  return () =>
    spy.mock.calls.map(([input, init]) => ({
      url: input instanceof Request ? input.url : String(input),
      request: new Request(input, init),
    }))
}

test('GET devuelve el JSON de la respuesta', async () => {
  server.use(http.get('/api/auth/me', () => HttpResponse.json(lupita)))
  await expect(api<Profile>('/api/auth/me')).resolves.toEqual(lupita)
})

test('GET no manda Content-Type ni cuerpo', async () => {
  server.use(http.get('/api/auth/me', () => HttpResponse.json(lupita)))
  await api('/api/auth/me')
  const [get] = sentTo('GET', '/api/auth/me')
  expect(get?.contentType).toBeNull()
  expect(await get?.body).toBe('')
})

test.each(['GET', 'POST'])('%s resuelve la ruta contra el origen de la app y manda la cookie', async (method) => {
  server.use(http.all('/api/x', () => HttpResponse.json({})))
  const calls = spyFetch()
  await api('/api/x', { method })
  expect(calls()).toHaveLength(1)
  const [call] = calls()
  // jsdom's fetch has no base URL: a relative one would not resolve.
  expect(call?.url).toBe(`${window.location.origin}/api/x`)
  expect(call?.request.method).toBe(method)
  expect(call?.request.credentials).toBe('include')
})

test('un cuerpo que es un objeto se manda como JSON', async () => {
  server.use(http.post('/api/x', () => HttpResponse.json({ ok: true })))
  const body = { email: 'lupita@example.com', password: 'ñandú-2026' }
  await expect(api('/api/x', { method: 'POST', body })).resolves.toEqual({ ok: true })
  const [post] = sentTo('POST', '/api/x')
  expect(post?.contentType).toMatch(JSON_TYPE)
  expect(JSON.parse((await post?.body) ?? '')).toEqual(body)
})

// A body that is already a string is sent as it is, not encoded again.
test('un cuerpo que ya es texto se manda tal cual', async () => {
  server.use(http.post('/api/x', () => new HttpResponse(null, { status: 204 })))
  await api('/api/x', { method: 'POST', body: '{"email":"lupita@example.com"}' })
  const [post] = sentTo('POST', '/api/x')
  expect(post?.contentType).toMatch(JSON_TYPE)
  expect(await post?.body).toBe('{"email":"lupita@example.com"}')
})

// The API answers 415 to a mutating request that is not JSON, even with no
// body (POST /api/auth/logout).
test.each(['POST', 'PUT', 'PATCH', 'DELETE'])('%s sin cuerpo igual manda Content-Type application/json', async (method) => {
  server.use(http.all('/api/x', () => new HttpResponse(null, { status: 204 })))
  await expect(api('/api/x', { method })).resolves.toBeUndefined()
  const [req] = sentTo(method, '/api/x')
  expect(req?.contentType).toMatch(JSON_TYPE)
  expect(await req?.body).toBe('')
})

test.each([
  { caso: '202 sin cuerpo', method: 'POST', respuesta: () => new HttpResponse(null, { status: 202 }) },
  { caso: '204 sin cuerpo', method: 'POST', respuesta: () => new HttpResponse(null, { status: 204 }) },
  { caso: '200 con el cuerpo vacío', method: 'GET', respuesta: () => new HttpResponse('', { status: 200 }) },
])('$caso devuelve undefined', async ({ method, respuesta }) => {
  server.use(http.all('/api/x', respuesta))
  await expect(api('/api/x', { method })).resolves.toBeUndefined()
})

test.each([
  { status: 400, code: 'user.email_invalid', message: 'El correo no es válido.' },
  { status: 401, code: 'auth.invalid_credentials', message: 'Correo o contraseña incorrectos.' },
  { status: 409, code: 'auth.email_taken', message: 'Ya existe una cuenta con ese correo.' },
  { status: 429, code: 'auth.too_many_attempts', message: 'Demasiados intentos.' },
  { status: 500, code: 'internal', message: 'Error inesperado.' },
])('$status lanza ApiError con el código $code y el mensaje del servidor', async ({ status, code, message }) => {
  server.use(http.post('/api/x', () => HttpResponse.json({ error: { code, message } }, { status })))
  const error = await api('/api/x', { method: 'POST', body: {} }).catch((e: unknown) => e)
  expect(error).toBeInstanceOf(ApiError)
  expect(error).toBeInstanceOf(Error)
  expect(error).toMatchObject({ status, code, message })
})

test.each([
  { caso: 'HTML de un proxy', status: 502, respuesta: () => HttpResponse.html('<h1>Bad Gateway</h1>', { status: 502 }) },
  { caso: 'sin cuerpo', status: 503, respuesta: () => new HttpResponse(null, { status: 503 }) },
  { caso: 'JSON de otra forma', status: 500, respuesta: () => HttpResponse.json({ message: 'boom' }, { status: 500 }) },
  { caso: 'error sin código', status: 400, respuesta: () => HttpResponse.json({ error: 'malo' }, { status: 400 }) },
])('un error con $caso lanza ApiError con el código internal', async ({ status, respuesta }) => {
  server.use(http.get('/api/x', respuesta))
  const error = await api('/api/x').catch((e: unknown) => e)
  expect(error).toBeInstanceOf(ApiError)
  expect(error).toMatchObject({ status, code: 'internal' })
})

test('sin red lanza ApiError con status 0 y código network', async () => {
  server.use(http.post('/api/x', () => HttpResponse.error()))
  const error = await api('/api/x', { method: 'POST', body: {} }).catch((e: unknown) => e)
  expect(error).toBeInstanceOf(ApiError)
  expect(error).toMatchObject({ status: 0, code: 'network' })
})
