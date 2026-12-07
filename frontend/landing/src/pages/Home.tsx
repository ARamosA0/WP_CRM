import type { ReactNode } from 'react'
import { list, soles, users, type Catalog, type Plan } from '../catalog'
import { Brand, Footer, Plate } from '../Layout'
import { TAGLINE, WHATSAPP_DISPLAY, WHATSAPP_URL } from '../site'

const primary =
  'inline-flex min-h-12 items-center justify-center rounded-control bg-anil px-6 text-lg font-bold text-blanco hover:bg-tinta'

export function Home({ appUrl, catalog }: { appUrl: string; catalog: Catalog }) {
  const signup = `${appUrl}/registro`
  const free = freePlan(catalog)
  return (
    <>
      <header className="bg-amarillo">
        <div className="mx-auto max-w-6xl px-5 pt-5 pb-8 sm:pt-8 sm:pb-12">
          <div className="flex flex-wrap items-start justify-between gap-x-4 gap-y-2">
            <Brand size="big" />
            <a
              href={`${appUrl}/ingresar`}
              className="inline-flex min-h-11 shrink-0 items-center rounded-control px-2 font-bold text-anil underline underline-offset-4"
            >
              Ingresar
            </a>
          </div>
          <p className="mt-3 text-xl font-bold sm:text-2xl">{TAGLINE}</p>
        </div>
      </header>

      <main>
        <section className="mx-auto grid max-w-6xl gap-10 px-5 pt-10 lg:grid-cols-[1fr_26rem] lg:items-center lg:pt-16">
          <div className="max-w-[36rem]">
            <h1 className="text-3xl font-bold text-balance lg:text-[2.5rem] lg:leading-tight">
              Tus clientes de WhatsApp, en orden.
            </h1>
            <p className="mt-4 text-lg">
              NIMBRA junta los mensajes de tu WhatsApp Business, te dice a quién contestar y a quién darle seguimiento,
              y te muestra cuánto vendes. Sigues usando WhatsApp en tu celular como siempre.
            </p>
            <p className="mt-6">
              <a href={signup} className={primary}>
                Crear cuenta gratis
              </a>
            </p>
            {free && (
              <p className="mt-2 text-gris">
                {free.included_users === 1 ? 'Gratis para ti solo' : `Gratis para ${users(free.included_users)}`}, sin
                fecha de vencimiento.
              </p>
            )}
          </div>
          <TodaySample />
        </section>

        <section aria-labelledby="servicios" className="mx-auto mt-20 max-w-6xl px-5">
          <h2 id="servicios" className="text-2xl font-bold">
            Todo lo que hace NIMBRA
          </h2>
          <div className="mt-6 grid gap-x-10 gap-y-12 rounded-hoja bg-blanco px-5 py-8 sm:px-8 lg:grid-cols-3">
            <Services title="Conecta">
              <li>
                <b>WhatsApp Business</b> con tu mismo número: contestas desde la app o desde el celular, y todo queda junto.
              </li>
              <li>
                <b>Instagram y Messenger</b> en la misma bandeja que WhatsApp.
              </li>
              <li>
                <b>Enlaces de origen:</b> sabes si el cliente llegó por tu anuncio, tu volante o tu estado.
              </li>
            </Services>
            <Services title="Organiza">
              <li>
                Cada persona que te escribe queda como <b>cliente</b>, con sus datos, notas y etiquetas.
              </li>
              <li>
                Cada <b>venta</b> avanza por etapas: Nuevo, Contactado, Negociación y Ganado.
              </li>
              <li>
                Tus <b>vendedores</b> atienden con su propio usuario, y tú ves quién atiende a quién.
              </li>
              <li>
                <b>Almacenamiento de archivos:</b> las fotos, audios y documentos de tus clientes quedan guardados.
              </li>
            </Services>
            <Services title="Crece">
              <li>
                <b>Hoy</b> te dice qué hacer: a quién contestar ya y a quién darle seguimiento.
              </li>
              <li>
                <b>Automatizaciones ya hechas:</b> contesta fuera de tu horario y te avisa de las ventas estancadas.
              </li>
              <li>
                <b>Editor visual</b> para armar tus propias automatizaciones.
              </li>
              <li>
                <b>IA</b> que te sugiere respuestas con lo que sabe de tu negocio.
              </li>
              <li>
                <b>Reportes:</b> cuánto vendes, de dónde llegan tus clientes y qué tan rápido contestas.
              </li>
            </Services>
          </div>
        </section>

        <Prices catalog={catalog} signup={signup} />

        <section aria-labelledby="preguntas" className="mx-auto mt-20 max-w-6xl px-5">
          <Plate id="preguntas">Preguntas frecuentes</Plate>
          <div className="mt-6 max-w-[44rem] divide-y divide-borde/40 rounded-hoja bg-blanco">
            <Question q="¿Tengo que dejar de usar WhatsApp en mi celular?">
              No. Conectas tu WhatsApp Business y sigues usándolo en el celular como siempre. Los mensajes llegan a los
              dos lados: contestas desde donde te quede más cómodo.
            </Question>
            <Question q="¿Necesito WhatsApp Business?">
              Sí, la app gratuita WhatsApp Business. Si hoy usas WhatsApp normal, NIMBRA te explica cómo pasarte en
              unos minutos, conservando tu número y tus chats.
            </Question>
            {catalog.plans.length > 0 && <Question q="¿Cuánto cuesta?">{howMuch(catalog)}</Question>}
            <Question q="¿Puedo traer mis chats de antes?">
              Sí. Al conectar tu WhatsApp puedes traer tus chats de los últimos 6 meses, y tus clientes de siempre
              quedan en NIMBRA.
            </Question>
            <Question q="¿Quién ve los datos de mis clientes?">
              Solo tú y los usuarios de tu negocio. Puedes descargarlos o borrarlos cuando quieras, y borrar los datos
              de un cliente que te lo pida, como manda la Ley 29733.
            </Question>
            <Question q="¿Funciona en la computadora?">
              Sí. NIMBRA funciona en el celular, la tablet y la computadora, desde el navegador. En el celular puedes
              instalarla como una app.
            </Question>
            <Question q="¿Meta me cobra algo?">
              Contestar a quien te escribió en las últimas 24 horas no tiene costo. Los mensajes que empiezas tú después
              de ese plazo van con plantillas, y Meta puede cobrarlos según sus tarifas.
            </Question>
          </div>
        </section>

        <section aria-labelledby="contacto" className="mx-auto mt-20 max-w-6xl px-5">
          <h2 id="contacto" className="text-2xl font-bold">
            ¿Tienes otra duda?
          </h2>
          <p className="mt-2 max-w-[36rem] text-lg">
            Escríbenos al {WHATSAPP_DISPLAY}. Te contestamos con NIMBRA, como lo harías tú con tus clientes.
          </p>
          <p className="mt-5 flex flex-wrap gap-3">
            <a
              href={WHATSAPP_URL}
              className="inline-flex min-h-12 items-center justify-center rounded-control border-2 border-anil px-6 text-lg font-bold text-anil hover:bg-anil-suave"
            >
              Escríbenos por WhatsApp
            </a>
            <a href={signup} className={primary}>
              Crear cuenta gratis
            </a>
          </p>
        </section>
      </main>
      <Footer />
    </>
  )
}

function Services({ title, children }: { title: string; children: ReactNode }) {
  return (
    <section aria-label={title}>
      <h3 className="inline-block rounded-letrero bg-amarillo px-3 py-1 font-letrero text-2xl leading-tight text-anil uppercase">
        {title}
      </h3>
      <ul className="mt-5 grid gap-4 [&_b]:font-bold">{children}</ul>
    </section>
  )
}

function Question({ q, children }: { q: string; children: ReactNode }) {
  return (
    <details className="group px-5 sm:px-6">
      {/* The "+" is drawn by CSS, so the question reads alone. */}
      <summary className="flex min-h-14 cursor-pointer list-none items-center justify-between gap-4 py-3 text-lg font-bold after:shrink-0 after:text-2xl after:leading-none after:text-anil after:content-['+'] group-open:after:rotate-45 motion-safe:after:transition-transform [&::-webkit-details-marker]:hidden">
        {q}
      </summary>
      <p className="max-w-[38rem] pb-5">{children}</p>
    </details>
  )
}

// The copy that depends on the catalog says only what the catalog has:
// the operator edits it (design §6.1), and a plan may come or go.

function freePlan(catalog: Catalog): Plan | undefined {
  return catalog.plans.find((p) => p.monthly_price === 0)
}

function paidPlans(catalog: Catalog): Plan[] {
  return catalog.plans.filter((p) => p.monthly_price > 0)
}

function howMuch(catalog: Catalog): string {
  const free = freePlan(catalog)
  const paid = paidPlans(catalog)
  const from = paid.length ? `planes desde ${soles(Math.min(...paid.map((p) => p.monthly_price)))} al mes` : ''
  if (free && from) {
    return `El plan ${free.name} no cuesta nada y no vence. Si necesitas más usuarios o más funciones, hay ${from}.`
  }
  if (free) return `El plan ${free.name} no cuesta nada y no vence.`
  return `Hay ${from}.`
}

// extraUsers is what each user beyond the included ones costs, or '' when
// the catalog has no plans.
function extraUsers(catalog: Catalog): string {
  const free = freePlan(catalog)
  const paid = paidPlans(catalog)
  const parts: string[] = []
  if (free) parts.push(`${soles(free.extra_user_price)} al mes en el plan ${free.name}`)
  const paidPrices = new Set(paid.map((p) => p.extra_user_price))
  if (paidPrices.size === 1) parts.push(`${soles(paid[0]!.extra_user_price)} al mes en los planes de pago`)
  else for (const p of paid) parts.push(`${soles(p.extra_user_price)} en el ${p.name}`)
  if (!parts.length) return ''
  let text = `Cada usuario adicional cuesta ${list(parts)}${paidPrices.size > 1 ? ', al mes' : ''}, sin tope.`
  if (paid.length) {
    text += free
      ? ` Los planes de pago se podrán contratar pronto; hoy empiezas con el plan ${free.name}.`
      : ' Los planes se podrán contratar pronto.'
  }
  return text
}

function Prices({ catalog, signup }: { catalog: Catalog; signup: string }) {
  const extra = extraUsers(catalog)
  return (
    <section aria-labelledby="precios" className="mx-auto mt-20 max-w-6xl px-5">
      <Plate id="precios">Precios</Plate>
      <p className="mt-4 max-w-[36rem] text-lg">
        Precios al mes, en soles. Empiezas gratis y cada plan incluye todo lo del anterior.
      </p>
      {/* A plan takes at least 17rem, so the columns follow the text size:
          4 on a PC, 2 on a tablet, 1 on a phone, fewer with bigger text. */}
      <ol aria-label="Planes" className="mt-6 flex flex-wrap gap-px overflow-hidden rounded-hoja bg-borde/40">
        {catalog.plans.map((plan, i) => (
          <PlanItem key={`${i}:${plan.code}`} plan={plan} previous={catalog.plans[i - 1]} />
        ))}
      </ol>
      {extra && <p className="mt-4 max-w-[44rem]">{extra}</p>}
      <p className="mt-6">
        <a href={signup} className={primary}>
          Crear cuenta gratis
        </a>
      </p>
    </section>
  )
}

function PlanItem({ plan, previous }: { plan: Plan; previous?: Plan }) {
  return (
    <li className="min-w-0 flex-[1_1_17rem] bg-blanco px-5 py-6 sm:px-6">
      <h3 className="text-xl font-bold">{plan.name}</h3>
      <p className="mt-2">
        <span className="text-[2.5rem] leading-none font-bold text-anil">{soles(plan.monthly_price)}</span>{' '}
        <span className="text-gris">{plan.monthly_price === 0 ? 'para siempre' : 'al mes'}</span>
      </p>
      <p className="mt-2 font-bold">
        {users(plan.included_users)}
        <span className="font-normal text-gris">, contándote a ti</span>
      </p>
      {plan.adds.length > 0 && (
        <>
          <p className="mt-4 text-gris">{previous ? `Todo lo de ${previous.name}, más:` : 'Incluye:'}</p>
          <ul className="mt-1 grid gap-1">
            {plan.adds.map((a, i) => (
              <li key={i} className="flex gap-2">
            <span aria-hidden="true" className="text-anil">
              ✓
            </span>
                {a}
              </li>
            ))}
          </ul>
        </>
      )}
    </li>
  )
}

// TodaySample is what the owner sees in Hoy: one example, drawn with the
// app's own pieces.
function TodaySample() {
  return (
    <figure className="overflow-hidden rounded-hoja bg-blanco">
      <div className="bg-amarillo px-5 py-3">
        <p aria-hidden="true" className="font-letrero text-2xl text-anil">
          HOY
        </p>
      </div>
      <ul className="divide-y divide-borde/30">
        <SampleRow name="Rosa Quispe" note="¿Tienen zapatillas talla 38?" tag="Contestar ya" tone="bg-chicha text-blanco" />
        <SampleRow
          name="Don Julio"
          note="Le pasaste el precio del terno hace 3 días."
          tag="Dar seguimiento"
          tone="bg-anil-suave text-anil"
        />
        <SampleRow name="Carmen Huamán" note="Compró unas sandalias por S/ 120." tag="Venta ganada" tone="bg-verde text-blanco" />
      </ul>
      <figcaption className="border-t border-borde/30 px-5 py-3 text-sm text-gris">
        Así se ve Hoy: lo que tienes que hacer, en orden.
      </figcaption>
    </figure>
  )
}

function SampleRow({ name, note, tag, tone }: { name: string; note: string; tag: string; tone: string }) {
  return (
    <li className="grid gap-1 px-5 py-4">
      <p className="flex flex-wrap items-center justify-between gap-2">
        <span className="font-bold">{name}</span>
        <span className={`rounded-full px-3 py-0.5 text-sm font-bold ${tone}`}>{tag}</span>
      </p>
      <p className="text-gris">{note}</p>
    </li>
  )
}
