// A fake of the Facebook JavaScript SDK for the app's tests: FB.login
// answers like Embedded Signup does, with the WA_EMBEDDED_SIGNUP message
// event (sent from Facebook's origin) and the login callback.

export type SignupOutcome =
  | { kind: 'finish'; code: string; wabaId: string; phoneNumberId?: string }
  | { kind: 'cancel' }
  | { kind: 'error'; message: string }

export type FakeFacebook = {
  inits: unknown[]
  logins: unknown[]
  // next is what the next FB.login answers.
  next: SignupOutcome
}

const FACEBOOK_ORIGIN = 'https://www.facebook.com'

function post(data: unknown, origin = FACEBOOK_ORIGIN) {
  window.dispatchEvent(new MessageEvent('message', { origin, data: JSON.stringify(data) }))
}

// installFakeFacebook puts a fake FB on window, as the SDK would once
// loaded, and returns what it was asked.
export function installFakeFacebook(next: SignupOutcome): FakeFacebook {
  const fake: FakeFacebook = { inits: [], logins: [], next }
  const w = window as unknown as { FB?: unknown }
  w.FB = {
    init(options: unknown) {
      fake.inits.push(options)
    },
    login(callback: (response: { authResponse: { code: string } | null; status: string }) => void, options: unknown) {
      fake.logins.push(options)
      const outcome = fake.next
      setTimeout(() => {
        switch (outcome.kind) {
          case 'finish': {
            const data: Record<string, string> = { waba_id: outcome.wabaId }
            if (outcome.phoneNumberId) data.phone_number_id = outcome.phoneNumberId
            // A page that is not Facebook tries to slip in another account.
            post({ type: 'WA_EMBEDDED_SIGNUP', event: 'FINISH_WHATSAPP_BUSINESS_APP_ONBOARDING', data: { waba_id: 'waba-falsa' } }, 'https://evilfacebook.com')
            post({ type: 'WA_EMBEDDED_SIGNUP', event: 'FINISH_WHATSAPP_BUSINESS_APP_ONBOARDING', data, version: 3 })
            callback({ authResponse: { code: outcome.code }, status: 'connected' })
            break
          }
          case 'cancel':
            post({ type: 'WA_EMBEDDED_SIGNUP', event: 'CANCEL', data: { current_step: 'PHONE_NUMBER_SETUP' }, version: 3 })
            callback({ authResponse: null, status: 'unknown' })
            break
          case 'error':
            post({ type: 'WA_EMBEDDED_SIGNUP', event: 'ERROR', data: { error_message: outcome.message }, version: 3 })
            callback({ authResponse: null, status: 'unknown' })
            break
        }
      }, 0)
    },
  }
  return fake
}

export function uninstallFakeFacebook() {
  delete (window as unknown as { FB?: unknown }).FB
}
