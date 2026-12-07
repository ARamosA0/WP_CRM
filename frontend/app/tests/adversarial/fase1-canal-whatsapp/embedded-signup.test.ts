// Adversarial (story 2, Embedded Signup): another page or frame posts a
// WA_EMBEDDED_SIGNUP message to slip in its own account. Only Facebook's
// exact origins count; anything else is ignored, and a result without a
// real FINISH from Facebook never becomes "finished".
import { afterEach, beforeEach, expect, test, vi } from 'vitest'
import { runSignup } from '../../../src/whatsapp/embeddedSignup'

type Login = (cb: (r: { authResponse?: { code?: string } | null }) => void, o: unknown) => void

function fb(login: Login) {
  return { init: () => {}, login } as Parameters<typeof runSignup>[0]
}

function post(data: unknown, origin: string) {
  window.dispatchEvent(new MessageEvent('message', { origin, data: typeof data === 'string' ? data : JSON.stringify(data) }))
}

const finish = (waba: string) => ({ type: 'WA_EMBEDDED_SIGNUP', event: 'FINISH_WHATSAPP_BUSINESS_APP_ONBOARDING', data: { waba_id: waba, phone_number_id: 'pn-' + waba } })

beforeEach(() => vi.useFakeTimers())
afterEach(() => vi.useRealTimers())

const FAKE_ORIGINS = [
  'https://evilfacebook.com',
  'https://www.facebook.com.evil.pe',
  'http://www.facebook.com',
  'https://facebook.com',
  'https://m.facebook.com',
  'https://www.facebook.com:8443',
  'https://WWW.FACEBOOK.COM',
  'null',
  '',
  window.location.origin,
]

test.each(FAKE_ORIGINS)('un FINISH desde el origen %j no conecta otra cuenta', async (origin) => {
  const result = runSignup(
    fb((cb) => {
      post(finish('waba-del-atacante'), origin)
      cb({ authResponse: { code: 'codigo' } })
    }),
    'cfg',
  )
  await vi.advanceTimersByTimeAsync(10_000)
  await expect(result).resolves.toEqual({ kind: 'failed' })
})

test('un FINISH falso antes del verdadero no gana: vale el de Facebook', async () => {
  const result = runSignup(
    fb((cb) => {
      post(finish('waba-falsa'), 'https://evilfacebook.com')
      post(finish('waba-real'), 'https://www.facebook.com')
      post(finish('waba-falsa-2'), window.location.origin)
      cb({ authResponse: { code: 'codigo' } })
    }),
    'cfg',
  )
  await expect(result).resolves.toEqual({ kind: 'finished', code: 'codigo', wabaId: 'waba-real', phoneNumberId: 'pn-waba-real' })
})

test('datos con forma rara desde Facebook no rompen ni inventan una cuenta', async () => {
  const weird: unknown[] = [
    'no es json',
    '{"type":"WA_EMBEDDED_SIGNUP"',
    null,
    42,
    { type: 'WA_EMBEDDED_SIGNUP', event: 42 },
    { type: 'WA_EMBEDDED_SIGNUP', event: 'FINISH', data: { waba_id: 123 } },
    { type: 'WA_EMBEDDED_SIGNUP', event: 'FINISH', data: { waba_id: '' } },
    { type: 'WA_EMBEDDED_SIGNUP', event: 'FINISH', data: null },
    { type: 'WA_EMBEDDED_SIGNUP', event: 'FINISH', data: { waba_id: { toString: 'x' } } },
    JSON.parse('{"__proto__":{"waba_id":"contaminado"},"type":"WA_EMBEDDED_SIGNUP","event":"FINISH"}'),
  ]
  const result = runSignup(
    fb((cb) => {
      for (const d of weird) {
        window.dispatchEvent(new MessageEvent('message', { origin: 'https://www.facebook.com', data: d }))
      }
      cb({ authResponse: { code: 'codigo' } })
    }),
    'cfg',
  )
  await vi.advanceTimersByTimeAsync(10_000)
  await expect(result).resolves.toEqual({ kind: 'failed' })
  expect(({} as Record<string, unknown>).waba_id).toBeUndefined()
})

test('un CANCEL falso de otra página no cancela un alta que Facebook terminó', async () => {
  const result = runSignup(
    fb((cb) => {
      post({ type: 'WA_EMBEDDED_SIGNUP', event: 'CANCEL', data: {} }, 'https://evilfacebook.com')
      post(finish('waba-real'), 'https://web.facebook.com')
      cb({ authResponse: { code: 'codigo' } })
    }),
    'cfg',
  )
  await expect(result).resolves.toMatchObject({ kind: 'finished', wabaId: 'waba-real' })
})
