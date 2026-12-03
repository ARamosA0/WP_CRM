// Client of the app's API (backend/api/openapi.yaml). The session travels in
// an HttpOnly cookie, so every call sends credentials; mutating calls are
// always JSON, which the API requires even without a body.

export class ApiError extends Error {
  status: number
  code: string
  constructor(status: number, code: string, message: string) {
    super(message)
    this.name = 'ApiError'
    this.status = status
    this.code = code
  }
}

// ApiInit is RequestInit whose body may be any value: a string is sent as
// it is, anything else as JSON.
export type ApiInit = Omit<RequestInit, 'body'> & { body?: unknown }

type ErrorBody = { error?: { code?: unknown; message?: unknown } }

// api calls path on the app's origin and returns the parsed JSON, or
// undefined for an empty answer (202, 204). A non-2xx answer throws an
// ApiError with the API's code and message ("internal" if the body is not
// the API's error shape); a request that never reaches the API throws an
// ApiError with status 0 and code "network".
export async function api<T>(path: string, init: ApiInit = {}): Promise<T> {
  const method = (init.method ?? 'GET').toUpperCase()
  const headers = new Headers(init.headers)
  let body: string | undefined
  if (method !== 'GET' && method !== 'HEAD') {
    headers.set('Content-Type', 'application/json')
    if (init.body !== undefined) body = typeof init.body === 'string' ? init.body : JSON.stringify(init.body)
  }

  let res: Response
  let text: string
  try {
    res = await fetch(new URL(path, window.location.origin), { ...init, method, headers, body, credentials: 'include' })
    text = await res.text()
  } catch {
    throw new ApiError(0, 'network', 'No se pudo conectar con el servidor.')
  }

  if (!res.ok) {
    const err = parse<ErrorBody>(text)?.error
    if (err && typeof err.code === 'string' && typeof err.message === 'string') {
      throw new ApiError(res.status, err.code, err.message)
    }
    throw new ApiError(res.status, 'internal', `Respuesta inesperada del servidor (${res.status}).`)
  }
  if (text === '') return undefined as T
  const data = parse<T>(text)
  if (data === undefined) throw new ApiError(res.status, 'internal', 'Respuesta inesperada del servidor.')
  return data
}

function parse<T>(text: string): T | undefined {
  try {
    return JSON.parse(text) as T
  } catch {
    return undefined
  }
}
