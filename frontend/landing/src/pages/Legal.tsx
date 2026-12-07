import type { ReactNode } from 'react'
import { Footer, SmallSign } from '../Layout'
import { PROVISIONAL, WHATSAPP_DISPLAY, WHATSAPP_URL } from '../site'

// Legal pages: static and provisional (design §6.13). The owner of the
// product writes the final texts (master plan §4). Data that is still
// missing goes in a <Missing>: findPlaceholders (render.tsx) finds it, and
// the build refuses to publish while any is left.

// Missing marks data the owner of the product still has to fill in.
function Missing({ children }: { children: string }) {
  return <mark className="rounded-letrero bg-amarillo px-1 text-tinta">{`[${children}]`}</mark>
}

const UPDATED = '7 de diciembre de 2026'

function LegalPage({ title, children }: { title: string; children: ReactNode }) {
  return (
    <>
      <SmallSign />
      <main className="mx-auto max-w-6xl px-5 pt-10">
        <article className="max-w-[42rem] rounded-hoja bg-blanco px-5 py-8 sm:px-10 [&_h2]:mt-8 [&_h2]:text-xl [&_h2]:font-bold [&_li]:mt-1 [&_p]:mt-3 [&_ul]:mt-3 [&_ul]:list-disc [&_ul]:pl-6">
          <h1 className="text-3xl font-bold">{title}</h1>
          <p className="text-gris">Última actualización: {UPDATED}.</p>
          <p className="rounded-control bg-anil-suave px-4 py-3 text-anil">
            {PROVISIONAL}: la versión definitiva la publicará NIMBRA antes de abrir el servicio al público.
          </p>
          {children}
        </article>
      </main>
      <Footer />
    </>
  )
}

function Contact() {
  return (
    <>
      escríbenos a <Missing>Correo de contacto</Missing> o por WhatsApp al{' '}
      <a href={WHATSAPP_URL} className="font-bold text-anil underline underline-offset-4">
        {WHATSAPP_DISPLAY}
      </a>
    </>
  )
}

export function Privacy() {
  return (
    <LegalPage title="Política de privacidad">
      <h2>Quién es responsable de tus datos</h2>
      <p>
        NIMBRA es un servicio de <Missing>Razón social</Missing>, con RUC <Missing>RUC</Missing> y domicilio en{' '}
        <Missing>Dirección</Missing>, Perú. Tratamos los datos personales según la Ley N.° 29733, Ley de Protección
        de Datos Personales, y su Reglamento. Para cualquier consulta sobre tus datos, <Contact />.
      </p>

      <h2>Qué datos tratamos</h2>
      <ul>
        <li>
          <b>De tu cuenta:</b> tu nombre, tu correo, el nombre y el giro de tu negocio, tu horario de atención y los
          usuarios que agregues.
        </li>
        <li>
          <b>De tu WhatsApp Business:</b> el número conectado, su nombre verificado y el permiso que Meta nos da para
          recibir y enviar tus mensajes. Ese permiso se guarda cifrado.
        </li>
        <li>
          <b>De tus clientes:</b> los mensajes que intercambian contigo, su nombre de perfil, su teléfono cuando
          WhatsApp lo comparte, y las notas, etiquetas y ventas que tú registres.
        </li>
        <li>
          <b>De uso:</b> registros técnicos (fecha, hora y errores) para que el servicio funcione y sea seguro. Solo
          usamos una cookie de sesión, necesaria para mantenerte dentro de tu cuenta.
        </li>
      </ul>

      <h2>Para qué los usamos</h2>
      <p>
        Para darte el servicio: mostrarte tus chats y clientes, enviar tus mensajes, avisarte lo que tienes que
        hacer y darte tus reportes. No vendemos datos ni los usamos para publicidad.
      </p>

      <h2>Los datos de tus clientes</h2>
      <p>
        Los datos de las personas que le escriben a tu negocio son de tu negocio: tú decides para qué los usas, y
        NIMBRA los trata por encargo tuyo, solo para darte el servicio.
      </p>

      <h2>Con quién los compartimos</h2>
      <ul>
        <li>Con Meta, para recibir y enviar los mensajes de WhatsApp, Instagram y Messenger que tú conectes.</li>
        <li>
          Con los proveedores que alojan el servicio (<Missing>Proveedor de alojamiento</Missing>), que solo los
          guardan por encargo nuestro.
        </li>
        <li>Con una autoridad, solo cuando la ley nos obligue.</li>
      </ul>

      <h2>Cuánto tiempo los guardamos</h2>
      <p>
        Mientras tu cuenta exista. Si la borras, borramos sus datos en un plazo de <Missing>Plazo de borrado</Missing>{' '}
        días, salvo lo que la ley nos obligue a conservar.
      </p>

      <h2>Tus derechos</h2>
      <p>
        Puedes pedir acceder a tus datos, corregirlos, cancelarlos u oponerte a su tratamiento. Para hacerlo, <Contact />.
        Te contestamos dentro de los plazos de la ley. Si no estás de acuerdo con la respuesta, puedes acudir a la
        Autoridad Nacional de Protección de Datos Personales.
      </p>

      <h2>Cómo los protegemos</h2>
      <p>
        Cada negocio solo ve sus propios datos, las conexiones van cifradas y los permisos de Meta se guardan
        cifrados.
      </p>

      <h2>Cambios</h2>
      <p>Si cambiamos esta política, lo diremos en esta página y te avisaremos en la app.</p>
    </LegalPage>
  )
}

export function Terms() {
  return (
    <LegalPage title="Términos y condiciones">
      <h2>El servicio</h2>
      <p>
        NIMBRA es una aplicación para atender a los clientes de tu negocio por WhatsApp: junta tus mensajes, ordena a
        tus clientes y ventas, y te avisa lo que tienes que hacer. Lo ofrece <Missing>Razón social</Missing>, con RUC{' '}
        <Missing>RUC</Missing>.
      </p>

      <h2>Tu cuenta</h2>
      <p>
        Para usar NIMBRA creas una cuenta con datos verdaderos y cuidas tu contraseña. Eres responsable de lo que se
        haga con tu cuenta y con los usuarios que agregues.
      </p>

      <h2>Tu WhatsApp</h2>
      <p>
        Para conectar tu número necesitas WhatsApp Business y aceptar las condiciones de Meta. Al usar NIMBRA te
        comprometes a cumplir las políticas de WhatsApp Business: no enviar mensajes que las personas no esperan ni
        contenido prohibido. Meta puede cobrar algunos mensajes según sus tarifas; ese cobro es entre tú y Meta.
      </p>

      <h2>Planes y pagos</h2>
      <p>
        El plan Gratis no tiene costo ni fecha de vencimiento. Los precios de los planes de pago se publican en
        la página principal de NIMBRA y se cobrarán cuando se puedan contratar; antes de cobrarte algo te mostraremos el precio y las
        condiciones.
      </p>

      <h2>Los datos de tus clientes</h2>
      <p>
        Tú eres responsable de los datos de las personas que le escriben a tu negocio y de usarlos según la Ley N.°
        29733. NIMBRA los trata por encargo tuyo, como explica la política de privacidad.
      </p>

      <h2>Disponibilidad</h2>
      <p>
        Trabajamos para que NIMBRA funcione siempre, pero puede tener interrupciones, por ejemplo si Meta deja de
        entregar los mensajes. Tus mensajes siguen llegando a tu celular.
      </p>

      <h2>Fin del servicio</h2>
      <p>
        Puedes borrar tu cuenta cuando quieras. Podemos suspender una cuenta que incumpla estos términos o las
        políticas de WhatsApp, y te avisaremos.
      </p>

      <h2>Ley aplicable</h2>
      <p>
        Estos términos se rigen por las leyes del Perú. Para cualquier consulta, <Contact />.
      </p>
    </LegalPage>
  )
}

export function DataDeletion() {
  return (
    <LegalPage title="Eliminación de datos">
      <p>Puedes borrar los datos de tu negocio o los de un cliente cuando quieras.</p>

      <h2>Borrar tu cuenta y todos los datos de tu negocio</h2>
      <ul>
        <li>En la app, entra a Más y elige borrar tu negocio. Antes puedes descargar sus datos.</li>
        <li>
          También puedes pedirlo: <Contact />, desde el correo con el que creaste tu cuenta.
        </li>
      </ul>
      <p>
        Borramos tu cuenta, tus usuarios, tus clientes, tus chats y el permiso de tu WhatsApp en un plazo de{' '}
        <Missing>Plazo de borrado</Missing> días, salvo lo que la ley nos obligue a conservar.
      </p>

      <h2>Borrar los datos de un cliente</h2>
      <p>
        Si una persona te pide borrar sus datos, entra a su ficha en Clientes y elige borrar sus datos. Se borran su
        nombre, su teléfono, sus mensajes, sus notas y sus ventas.
      </p>

      <h2>Quitar el acceso desde Facebook</h2>
      <p>
        Si conectaste NIMBRA con tu cuenta de Facebook, también puedes quitarle el acceso desde Facebook, en
        Configuración y privacidad, Configuración, Integraciones comerciales. Así NIMBRA deja de recibir tus mensajes.
      </p>

      <h2>¿Dudas?</h2>
      <p>
        Si tienes dudas, <Contact />.
      </p>
    </LegalPage>
  )
}
