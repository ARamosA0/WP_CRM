import type { MetaSetup } from './api'

// Embedded Signup v4 of Meta for the WhatsApp Business app (coexistence):
// the owner keeps using WhatsApp on the phone
// (docs/superpowers/plans/2026-12-04-fase-1-stack.md).

// The WA_EMBEDDED_SIGNUP events come only from these origins. Meta's
// sample accepts any origin ending in facebook.com, which also accepts
// evilfacebook.com: the comparison here is exact.
export const FACEBOOK_ORIGINS = ['https://www.facebook.com', 'https://web.facebook.com']

const SDK_URL = 'https://connect.facebook.net/es_LA/sdk.js'

// If the login callback brings the code but Facebook's event has not come
// yet, it is waited for this long.
const SESSION_INFO_WAIT_MS = 5_000

// A stalled network or a blocker may never load the SDK, or load an empty
// script: after this long the owner is told and can try again.
export const SDK_LOAD_TIMEOUT_MS = 30_000

type LoginResponse = { authResponse?: { code?: string } | null }

type FacebookSdk = {
  init(options: { appId: string; autoLogAppEvents: boolean; xfbml: boolean; version: string }): void
  login(callback: (response: LoginResponse) => void, options: Record<string, unknown>): void
}

type FacebookWindow = Window & { FB?: FacebookSdk; fbAsyncInit?: () => void }

export type SignupResult =
  | { kind: 'finished'; code: string; wabaId: string; phoneNumberId?: string }
  | { kind: 'canceled' }
  | { kind: 'failed' }

// The app and version each loaded SDK was initialized with.
const initialized = new WeakMap<FacebookSdk, string>()
let loading: Promise<FacebookSdk> | null = null

// loadSdk loads the Facebook SDK once, only where Embedded Signup opens,
// and initializes it with the app of the environment.
export function loadSdk(setup: MetaSetup): Promise<FacebookSdk> {
  const w = window as FacebookWindow
  const init = (fb: FacebookSdk) => {
    const key = `${setup.app_id}/${setup.graph_version}`
    if (initialized.get(fb) !== key) {
      fb.init({ appId: setup.app_id, autoLogAppEvents: true, xfbml: false, version: setup.graph_version })
      initialized.set(fb, key)
    }
    return fb
  }
  if (w.FB) return Promise.resolve(init(w.FB))
  loading ??= new Promise<FacebookSdk>((resolve, reject) => {
    const script = document.createElement('script')
    // A failed load is forgotten, so the next try loads the SDK again.
    const fail = () => {
      clearTimeout(timer)
      script.remove()
      loading = null
      reject(new Error('El SDK de Facebook no cargó.'))
    }
    const timer = setTimeout(fail, SDK_LOAD_TIMEOUT_MS)
    w.fbAsyncInit = () => {
      if (!w.FB) return fail()
      clearTimeout(timer)
      resolve(w.FB)
    }
    script.src = SDK_URL
    script.async = true
    script.defer = true
    script.crossOrigin = 'anonymous'
    script.onerror = fail
    document.body.appendChild(script)
  })
  return loading.then(init)
}

type SessionInfo = { event?: unknown; type?: unknown; data?: { waba_id?: unknown; phone_number_id?: unknown } }

function parse(data: unknown): SessionInfo | null {
  if (typeof data === 'string') {
    try {
      return JSON.parse(data) as SessionInfo
    } catch {
      return null
    }
  }
  return typeof data === 'object' && data !== null ? (data as SessionInfo) : null
}

// runSignup opens Embedded Signup and resolves with its outcome: the code
// for the API and the account and number Facebook reported, or that the
// owner left it, or that it failed.
export function runSignup(fb: FacebookSdk, configId: string): Promise<SignupResult> {
  return new Promise((resolve) => {
    let info: { wabaId: string; phoneNumberId?: string } | null = null
    let ended: 'cancel' | 'error' | null = null
    // undefined: the login has not answered; null: it answered without code.
    let code: string | null | undefined
    let timer: ReturnType<typeof setTimeout> | undefined
    let done = false

    const finish = (result: SignupResult) => {
      if (done) return
      done = true
      clearTimeout(timer)
      window.removeEventListener('message', onMessage)
      resolve(result)
    }

    const settle = () => {
      if (code === undefined) return
      if (code === null) {
        finish(ended === 'error' ? { kind: 'failed' } : { kind: 'canceled' })
        return
      }
      if (info) {
        finish({ kind: 'finished', code, ...info })
        return
      }
      if (ended) finish(ended === 'error' ? { kind: 'failed' } : { kind: 'canceled' })
      else timer ??= setTimeout(() => finish({ kind: 'failed' }), SESSION_INFO_WAIT_MS)
    }

    function onMessage(e: MessageEvent) {
      if (!FACEBOOK_ORIGINS.includes(e.origin)) return
      const msg = parse(e.data)
      if (!msg || msg.type !== 'WA_EMBEDDED_SIGNUP' || typeof msg.event !== 'string') return
      if (msg.event.startsWith('FINISH')) {
        const waba = msg.data?.waba_id
        const phone = msg.data?.phone_number_id
        if (typeof waba === 'string' && waba !== '') {
          info = { wabaId: waba, ...(typeof phone === 'string' && phone !== '' ? { phoneNumberId: phone } : {}) }
        }
      } else if (msg.event === 'CANCEL') {
        ended = 'cancel'
      } else if (msg.event === 'ERROR') {
        ended = 'error'
      }
      settle()
    }

    window.addEventListener('message', onMessage)
    // The SDK requires a plain (not async) callback.
    fb.login(
      (response) => {
        const c = response.authResponse?.code
        code = typeof c === 'string' && c !== '' ? c : null
        settle()
      },
      {
        config_id: configId,
        response_type: 'code',
        override_default_response_type: true,
        extras: { setup: {}, featureType: 'whatsapp_business_app_onboarding', sessionInfoVersion: '3' },
      },
    )
  })
}
