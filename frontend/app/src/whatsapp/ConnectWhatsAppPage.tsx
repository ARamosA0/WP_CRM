import { useState } from 'react'
import { Link } from 'react-router'
import { ApiError } from '../api/client'
import { Letrero, Section } from '../shell/Letrero'
import { fetchSetup, isAlreadyConnected, useConnect, useConnection, type Connection } from './api'
import { loadSdk, runSignup } from './embeddedSignup'

const primary = 'min-h-12 rounded-control bg-anil px-5 text-base font-bold text-blanco disabled:opacity-70'
const secondary = 'min-h-12 rounded-control border border-borde bg-blanco px-5 text-left text-base font-bold text-anil'

const FAILED = 'No pudimos conectar tu WhatsApp. Intenta de nuevo.'
const CANCELED = 'No terminaste de conectar tu WhatsApp. Cuando quieras, inténtalo de nuevo.'

// ConnectWhatsAppPage connects the business's WhatsApp Business number
// with Embedded Signup. It first asks which WhatsApp the owner uses: the
// connection needs WhatsApp Business, and moving to it keeps the number
// and the chats.
export function ConnectWhatsAppPage() {
  const connection = useConnection()
  return (
    <>
      <Letrero title="WhatsApp" />
      <Section>
        {connection.data?.disconnected ? (
          <Reconnect connection={connection.data} />
        ) : connection.data?.connected ? (
          <Connected connection={connection.data} />
        ) : connection.isPending ? (
          <p className="text-gris">Revisando tu WhatsApp…</p>
        ) : (
          <Steps />
        )}
      </Section>
    </>
  )
}

function Steps() {
  const [step, setStep] = useState<'ask' | 'guide' | 'connect'>('ask')
  if (step === 'guide') return <Guide onReady={() => setStep('connect')} />
  if (step === 'connect') return <Connect />
  return (
    <div className="rounded-hoja bg-blanco px-5 py-6">
      <h2 className="text-lg font-bold">¿Tu número usa WhatsApp Business?</h2>
      <p className="mt-1 text-gris">
        Es la app verde con una “B”. NIMBRA se conecta a WhatsApp Business, y tú sigues usándolo en tu celular como siempre.
      </p>
      <div className="mt-5 grid gap-3">
        <button type="button" className={secondary} onClick={() => setStep('connect')}>
          Sí, uso WhatsApp Business
        </button>
        <button type="button" className={secondary} onClick={() => setStep('guide')}>
          No, uso WhatsApp normal
        </button>
      </div>
    </div>
  )
}

function Guide({ onReady }: { onReady: () => void }) {
  return (
    <div className="rounded-hoja bg-blanco px-5 py-6">
      <h2 className="text-lg font-bold">Pásate a WhatsApp Business</h2>
      <p className="mt-1 text-gris">Es gratis y conservas tu número y tus chats. Toma unos minutos.</p>
      <ol className="mt-4 grid list-decimal gap-3 pl-6 marker:font-bold marker:text-anil">
        <li>En tu WhatsApp, guarda una copia de tus chats: Ajustes, Chats, Copia de seguridad.</li>
        <li>Instala WhatsApp Business desde Play Store o App Store.</li>
        <li>Ábrelo y escribe tu mismo número. La app te ofrece pasar tus chats: acepta.</li>
        <li>Pon el nombre de tu negocio y vuelve aquí.</li>
      </ol>
      <button type="button" className={`${primary} mt-6 w-full`} onClick={onReady}>
        Ya uso WhatsApp Business
      </button>
    </div>
  )
}

// useSignup runs Embedded Signup and sends its result to the API, which
// connects the number, or connects it again when Meta disconnected it.
function useSignup() {
  const connect = useConnect()
  const [working, setWorking] = useState(false)
  const [problem, setProblem] = useState<string | null>(null)

  async function start() {
    setWorking(true)
    setProblem(null)
    try {
      const setup = await fetchSetup()
      const fb = await loadSdk(setup)
      const result = await runSignup(fb, setup.config_id)
      if (result.kind === 'canceled') {
        setProblem(CANCELED)
        return
      }
      if (result.kind === 'failed') {
        setProblem(FAILED)
        return
      }
      await connect.mutateAsync({
        code: result.code,
        waba_id: result.wabaId,
        ...(result.phoneNumberId ? { phone_number_id: result.phoneNumberId } : {}),
      })
    } catch (err) {
      // useConnect shows the number as it is now.
      if (isAlreadyConnected(err)) return
      setProblem(err instanceof ApiError && err.code !== 'internal' && err.code !== 'network' ? err.message : FAILED)
    } finally {
      setWorking(false)
    }
  }

  return { start, working, problem }
}

// SignupButton is the button that opens Embedded Signup, with what went
// wrong above it and what to do while the window of Meta is open below it.
function SignupButton({ label }: { label: string }) {
  const { start, working, problem } = useSignup()
  return (
    <>
      <div role="alert" className="empty:hidden">
        {problem && <p className="mt-4 text-rojo">{problem}</p>}
      </div>
      <button type="button" className={`${primary} mt-5 w-full`} onClick={start} disabled={working}>
        {label}
      </button>
      {working && (
        <p className="mt-3 text-gris" aria-live="polite">
          Termina los pasos en la ventana de Meta…
        </p>
      )}
    </>
  )
}

function Connect() {
  return (
    <div className="rounded-hoja bg-blanco px-5 py-6">
      <h2 className="text-lg font-bold">Conecta tu WhatsApp Business</h2>
      <p className="mt-1 text-gris">
        Se abre una ventana de Meta. Elige tu negocio y tu número, y confirma en tu celular cuando WhatsApp te lo pida.
      </p>
      <SignupButton label="Conectar WhatsApp" />
    </div>
  )
}

// Reconnect is the page while Meta has the number disconnected: the same
// Embedded Signup connects it again, and nothing of the business is lost.
function Reconnect({ connection }: { connection: Connection }) {
  return (
    <div className="rounded-hoja border-l-4 border-chicha bg-blanco px-5 py-6">
      <h2 className="text-lg font-bold text-chicha">Tu WhatsApp se desconectó</h2>
      <p className="mt-1 text-xl font-bold">{connection.display_phone_number}</p>
      <p className="mt-3">
        Mientras siga desconectado, los mensajes de tus clientes no llegan a NIMBRA. Tus clientes y tus chats siguen
        aquí.
      </p>
      <p className="mt-3 text-gris">
        Se abre una ventana de Meta. Elige tu número y confirma en tu celular cuando WhatsApp te lo pida.
      </p>
      <SignupButton label="Reconectar" />
    </div>
  )
}

function Connected({ connection }: { connection: Connection }) {
  return (
    <div className="rounded-hoja bg-blanco px-5 py-6">
      <p className="font-bold text-verde">WhatsApp conectado</p>
      <p className="mt-1 text-xl font-bold">{connection.display_phone_number}</p>
      {connection.verified_name && <p className="text-gris wrap-anywhere">{connection.verified_name}</p>}
      <p className="mt-4">Los mensajes que te escriban llegan a Chats. Sigue usando WhatsApp en tu celular como siempre.</p>
      <Link to="/chats" className={`${primary} mt-5 inline-flex items-center`}>
        Ver Chats
      </Link>
    </div>
  )
}
