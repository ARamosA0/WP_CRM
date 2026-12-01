# CRM de WhatsApp para negocios de barrio: documento de diseño

- **Fecha:** 2026-11-30
- **Estado:** aprobado con cambios por el dueño del producto (v2: Perú, sin RabbitMQ por ahora, landing, enlaces de origen, módulos verticales, estructura del backend)
- **Bocetos aprobados (estructura, no diseño visual final):** `2026-11-30-wa-crm-bocetos/movil.html` y `2026-11-30-wa-crm-bocetos/pc.html`. Usan ejemplos mexicanos (+52, "abarrotes"); el producto es para Perú.

Convención:
- **[decisión del dueño del producto]**: decidido por el dueño del producto en la conversación.
- **[propuesta aceptada]**: propuesta mía que el dueño del producto aprobó.
- **[mi decisión]**: decisión mía, pendiente de revisión (ver §12).

---

## 1. Intención y porqué

Es un SaaS multiempresa que conecta el WhatsApp de un negocio pequeño de barrio con un sistema sencillo de clientes y ventas.

El problema: hoy el dueño de una zapatería o de una bodega atiende desde su celular, con los chats revueltos. Se le olvida dar seguimiento, no sabe quién está por comprar y, si tiene vendedores, no sabe quién atiende a quién ni qué tan rápido responden.

El centro del producto es **la conexión con WhatsApp y la generación de leads** [decisión del dueño del producto]: cada persona que escribe se convierte en un cliente organizado, con sus ventas avanzando por un embudo. Todo lo demás se construye sobre esa base: automatizaciones, IA, reportes, otros canales y módulos por giro.

**Modelo de negocio** [decisión del dueño del producto]:

- WhatsApp gratis, solo con el dueño como usuario.
- Agregar vendedores tiene un costo bajo.
- Las funciones extra se pagan: Instagram, Facebook Messenger, enlaces de origen para reels, TikToks y shorts, el editor visual de automatizaciones, los reportes completos, el almacenamiento de archivos y el uso de IA.
- Cada compra se puede hacer con un pago único que cubre X meses o con una suscripción de cobro automático, por Mercado Pago.
- Una **landing page pública** muestra todos los servicios y sus precios.

**Crecimiento** [decisión del dueño del producto]: el producto debe poder crecer con módulos para otros tipos de negocio pequeño. Ejemplos: agenda de citas para peluquerías, clínicas de barrio o clases particulares.

## 2. Para quién

- **Clientes del SaaS:** micro y pequeños negocios de barrio, como sastrerías, zapaterías, bodegas (abarrotes) y tiendas pequeñas [decisión del dueño del producto]. Equipos de 1 a ~10 personas, con poca experiencia en software.
- **País:** **Perú** [decisión del dueño del producto].
  - Moneda: soles (PEN).
  - Zona horaria: `America/Lima` (UTC−5, sin horario de verano).
  - Teléfonos: +51.
  - Textos en español peruano: "bodega", no "abarrotes".
- **Usuarios dentro de cada negocio:**
  - **Dueño (administrador):** ve todo, configura y asigna.
  - **Vendedor:** atiende sus clientes y los que están sin asignar.
- **Operador de la plataforma:** administra el catálogo de planes, precios y negocios desde un panel propio.
- **Contexto de uso** [decisión del dueño del producto]: la app web se usa sobre todo desde el **celular o la tablet**, abierta todo el día. También debe funcionar **bien en PC**, al mismo nivel y no como algo secundario.

## 3. Objetivos, no objetivos y antiobjetivos

### Objetivos

1. Que un negocio conecte su número de WhatsApp Business en minutos y **siga usando la app del celular** (coexistencia).
2. Que cada persona que escribe quede registrada como cliente, con sus ventas en un embudo.
3. Que el dueño abra la app y sepa **qué tiene que hacer hoy**.
4. Que el plan gratuito le cueste a la plataforma casi nada por negocio.
5. Que el cobro de vendedores y funciones extra funcione con Mercado Pago, con pago único o suscripción.
6. Que se puedan agregar módulos nuevos (otros canales, otros giros) sin reescribir los existentes.

### No objetivos (fuera de alcance de este diseño)

- Facturación electrónica SUNAT dentro del producto. Los comprobantes de la plataforma a sus clientes se resuelven fuera del sistema (ver §10).
- Formularios de anuncios (Facebook Lead Ads y Google Ads) [decisión del dueño del producto: se eliminó Google Ads].
- Campañas masivas o difusiones de marketing.
- Inventario, punto de venta y catálogo de productos con existencias.
- App nativa en tiendas de apps. La app es web instalable (PWA).
- Llamadas de voz o video. Grupos de WhatsApp.
- Números de WhatsApp que viven solo en la API, sin app en el celular [decisión del dueño del producto: **solo coexistencia**].
- RabbitMQ en esta etapa. Se incorporará más adelante (§7.3) [decisión del dueño del producto].

### Antiobjetivos (aunque funcione técnicamente, sería un fracaso si…)

- …el dueño tiene que dejar de usar WhatsApp en su celular para usar el producto.
- …la configuración exige conocimientos técnicos (tokens, apps de Meta, editores complejos) en el plan gratuito.
- …la IA le manda a un cliente un mensaje que nadie aprobó, o inventa precios.
- …un negocio ve datos de otro.
- …se pierden mensajes de clientes porque el sistema estaba caído o reiniciándose.
- …un pago fallido borra datos del negocio.
- …agregar un módulo nuevo obliga a modificar los módulos existentes.

## 4. Restricciones

### Meta / WhatsApp Business Platform (Cloud API)

Verificado en la documentación oficial de Meta el 2026-11-30. Lo marcado "verificar" no se pudo confirmar.

- **Tech Provider.** Para dar de alta negocios con Embedded Signup, la plataforma debe ser *Tech Provider* de Meta. El proceso es: verificación del negocio → revisión de la app (permisos `whatsapp_business_management` y `whatsapp_business_messaging` con acceso avanzado, URL de política de privacidad, ícono de 1024×1024, nombre sin marcas de Meta) → verificación de acceso.
  - Al completarlo, el límite es de **200 negocios nuevos por semana móvil**.
  - El trámite tarda semanas y **se inicia en paralelo a la Fase 0**.
  - Requiere tener **publicada la política de privacidad**.
- **Embedded Signup v4.** Las versiones v2 y v3 quedaron obsoletas el 15 de octubre de 2026.
- **Coexistencia:**
  - Requiere WhatsApp Business app versión 2.24.17 o superior. No funciona con WhatsApp normal: el alta guía al dueño a pasarse a WhatsApp Business, que es gratis y conserva número y chats.
  - **Perú figura con soporte completo** según un proveedor; verificar en la lista oficial de Meta antes del lanzamiento.
  - Historial de los últimos 6 meses si el negocio acepta. La sincronización debe iniciarse en las 24 h posteriores al alta y llega por el webhook `history`.
  - Los contactos llegan por `smb_app_state_sync`.
  - Los mensajes enviados desde el celular llegan como **ecos** por `smb_message_echoes`, sin indicar quién los escribió.
  - En la app del celular se desactivan las listas de difusión, los mensajes de una sola vista y temporales, y la ubicación en tiempo real. Los grupos no se sincronizan.
  - Los dispositivos vinculados (WhatsApp Web) se desvinculan al conectar.
  - Si el celular principal pasa unos **14 días** sin abrir la app, Meta desconecta el número (llega por `account_update`).
  - Rendimiento fijo de 20 mensajes por segundo.
- **Ventana de atención de 24 h.** Fuera de ella solo se permiten **plantillas aprobadas por Meta**.
- **Precios (vigentes desde el 1 de octubre de 2026):** cobro por mensaje entregado, facturado al negocio.
  - Mensajes de servicio: 1,000 gratis al mes por número y después se cobran.
  - Las plantillas se cobran.
  - Los mensajes dentro de una ventana de "punto de entrada gratuito" (Click-to-WhatsApp) no se cobran.
  - **Verificar:** si los negocios dados de alta por un Tech Provider necesitan un método de pago en Meta incluso en el plan gratuito.
- **Archivos multimedia:** Meta solo los conserva por tiempo limitado, y las URLs de descarga caducan en minutos.
- **Webhooks:** todo webhook de Meta trae la cabecera `X-Hub-Signature-256` y debe verificarse.

### Mercado Pago (Perú)

- La documentación de Mercado Pago Perú incluye **Suscripciones** (`/preapproval`, `/preapproval_plan`) con "dinero en cuenta, tarjeta de crédito o débito, Yape", y **Checkout Pro** (preferencias) con "tarjeta de crédito o débito, cuenta Mercado Pago y Yape".
- **Verificar en sandbox:** cobro en PEN, disponibilidad efectiva de cada producto en la cuenta peruana y si PagoEfectivo funciona con Checkout Pro.

### Legales (Perú)

- Ley N.º 29733 de Protección de Datos Personales y su reglamento vigente:
  - Política de privacidad publicada.
  - Consentimiento.
  - Atención de los derechos ARCO (acceso, rectificación, cancelación y oposición).
  - Exportación y eliminación de datos del negocio.
- Meta exige además una URL o instrucciones de eliminación de datos.

### Técnicas [decisión del dueño del producto]

- Frontend: **React + Tailwind**.
- Backend: **Go**.
- Base de datos: **PostgreSQL**.
- **Sin RabbitMQ por ahora:** los eventos viajan por PostgreSQL detrás de una interfaz que permitirá conectar RabbitMQ después (§7.3).
- Repositorio en **GitHub** (`ARamosA0/WP_CRM`, ya creado) y CI con **GitHub Actions**.
- Hosting por decidir. El sistema corre en contenedores para no atarse a un proveedor.
- Estructura del backend y capas por módulo definidas por el dueño del producto (§7.2).

### De costo

- El plan gratuito no debe generar costos variables relevantes. Sin almacenamiento de archivos y con IA limitada a un cupo de prueba.

## 5. Enfoques considerados

| Enfoque | Qué es | Lo que cede | Resultado |
|---|---|---|---|
| **A. Monolito modular con eventos** | Un repo en Go dividido en módulos sin dependencias cruzadas, que se comunican por eventos. Se despliega como 3 procesos (receptor, api, workers) desde el mismo código, con una sola base Postgres. | Todo se despliega junto. Se escala por tipo de proceso, no por módulo. | **Elegido** [decisión del dueño del producto]. Al inicio los eventos van por Postgres (outbox y cola en tablas) y RabbitMQ se conecta después detrás de la misma interfaz. Puede pasar a microservicios en producción. |
| B. Microservicios desde el inicio | 6 a 8 servicios con base propia, comunicados por un broker. | Mucha más infraestructura, errores distribuidos, reportes que juntan datos de todos, mayor costo base, más tiempo hasta la primera versión. | Descartado por ahora. Es el destino posible (§7.9). |

## 6. Producto

### 6.1 Planes, catálogo y cobros

**Qué se vende** [decisión del dueño del producto]:

- **Plan gratuito:** WhatsApp con un número y un solo usuario (el dueño).
- **Planes de vendedores.**
- **Upgrades:** Instagram, Facebook Messenger, enlaces de origen, el editor visual de automatizaciones, los reportes completos, el almacenamiento de archivos, los cupos de IA y, en el futuro, los módulos por giro.
- **Formas de pago:** pago único por X meses o suscripción con cobro automático.

**Cómo funciona** [propuesta aceptada]:

- **Permisos con vencimiento.** Cada compra otorga al negocio un *permiso* (por ejemplo "+1 vendedor", "IA: 300 usos/mes", "Instagram activo", "Enlaces de origen", "Almacenamiento: N GB") con fecha de inicio y de fin.
  - Pago único: el fin es la fecha de compra más X meses.
  - Suscripción: cada cobro exitoso extiende el fin un periodo.
  - El resto del sistema solo pregunta "¿este negocio tiene el permiso X vigente?".
- **Vendedores:** se cobran por vendedor y por mes.
- **IA:** se vende como cupo mensual. El cupo se reinicia cada mes.
- **Avisos de vencimiento** (pago único): 7 días antes y el mismo día, con botón para renovar.
- **Al vencer un permiso** se apaga la función y **nunca se borran datos**. El dueño conserva todo lo del plan gratuito.
- **Pago de suscripción fallido:** hay un periodo de gracia y después se trata igual que un vencimiento.
- **Catálogo administrable:** el operador maneja desde su panel (§6.11) productos, precios en PEN, duraciones, el permiso que otorga cada uno y promociones. **La landing (§6.13) lee los precios de este mismo catálogo.**

### 6.2 Alta del negocio y conexión de WhatsApp [propuesta aceptada]

1. **Registro:** nombre del negocio, giro (zapatería, sastrería, bodega, tienda…), zona horaria (por defecto `America/Lima`) y **horario de atención**.
2. **Conectar WhatsApp** (solo coexistencia):
   - Si el dueño usa WhatsApp normal, la app le explica cómo pasarse a WhatsApp Business conservando número y chats.
   - Después abre Embedded Signup v4: el dueño inicia sesión con Facebook, elige su número de WhatsApp Business y escanea el código desde la app.
   - El sistema intercambia el código por el token del negocio y se suscribe a los webhooks.
3. **Importación del historial (6 meses):** se ofrece en el alta y se avisa que solo se puede hacer en las primeras 24 h. Reglas [mi decisión]:
   - Solo se crea cliente para los contactos **con conversación** en el historial.
   - La libreta de contactos del celular solo se usa para completar nombres.
   - Los clientes importados entran **sin venta abierta** y sus chats **no entran a "Sin responder" ni a Hoy**.
4. **Plantillas iniciales:** juego **fijo** de plantillas *utility* provisto por la plataforma (por ejemplo, "Hola {{nombre}}, ¿pudiste ver lo que te enviamos?"), registrado en Meta al conectar.
   - En esta versión no hay plantillas propias del dueño.
   - Se sigue el estado de cada plantilla y se ocultan las que no se pueden usar [mi decisión].
5. **Ficha del negocio** (opcional, para la IA) e **instalación de la app** con activación de notificaciones.

**Estado de la conexión:**

- Si Meta desconecta el número, el negocio ve un aviso fijo con un botón para reconectar y recibe un correo.
- Antes de llegar a los 14 días de inactividad, la app avisa: "Abre WhatsApp en tu celular para no desconectarte".

### 6.3 Clientes y ventas [propuesta aceptada]

- **Cliente** = la persona.
  - Se crea automáticamente la primera vez que un número escribe.
  - Es permanente y guarda nombre, teléfono, identidades por canal, etiquetas, origen, vendedor, notas, historial de conversaciones y de compras.
- **Venta** = cada intento de venderle algo. **Lo que avanza por el embudo es la venta.**
  - **Etapas:** Nuevo → Contactado → Negociación → Ganado, más **Perdido**.
  - **Campos:** qué busca, monto estimado, monto final (se pide, opcional, al ganar), vendedor, origen, motivo de pérdida y fechas de cada cambio de etapa.
- **Una sola venta abierta por cliente** a la vez [mi decisión]. Si el cliente pide otra cosa, se agrega a lo que busca esa misma venta.
- **Cliente que regresa:** si escribe sin venta abierta, se abre una venta nueva en "Nuevo" marcada como "cliente que regresa". Si el mensaje no era de compra, el vendedor la **descarta**. Una venta descartada no cuenta como perdida.
- **Pausa tras cerrar** [mi decisión]: durante las **48 h** posteriores a que una venta se gana, se pierde o se descarta, los mensajes del cliente no abren una venta nueva automáticamente. El vendedor puede abrirla con "Nueva venta".
- **"No es cliente"** [mi decisión]: marca para proveedores, familia, etc. Sus mensajes llegan a Chats, pero no abren ventas, no entran a "Sin responder" ni a Hoy y no cuentan en los reportes.
- **Origen:**
  - **Automático** con los datos de referencia de anuncios Click-to-WhatsApp o con el código de un enlace de origen (§6.10).
  - **Manual** en cualquier otro caso.
- **Etapas fijas** para todos los negocios [mi decisión].

### 6.4 Bandeja de entrada (Chats)

- Lista de conversaciones con la etapa de la venta abierta, el aviso de "sin responder" y su antigüedad, y filtros: Todos / Sin responder / Míos / por etapa.
- **Conversación:**
  - Franja superior con la etapa (editable), qué busca, el monto, el vendedor y las etiquetas.
  - Cada mensaje indica quién lo envió. Los enviados desde el celular del negocio se marcan como "desde el celular".
- **Ventana de 24 h visible:** cuando la ventana está cerrada, se muestra "elige una plantilla" con aviso de costo. Un ajuste del dueño decide si los vendedores pueden enviar plantillas (activado por defecto) [mi decisión].
- **"Marcar como atendido"** [mi decisión]: saca la conversación de "Sin responder" sin enviar nada. Las reacciones no cuentan como mensaje sin responder.
- **Estados de entrega:** enviado, entregado, leído y fallido (con el motivo).
- **Etiquetas** libres e **historial completo** del cliente.
- **Archivos** [decisión del dueño del producto: guardarlos es de pago]:
  - Plan gratuito: se piden a Meta al abrirlos, mientras Meta los conserve. Si ya no están, se muestra "archivo no disponible" con la opción de activar el almacenamiento.
  - Con el permiso de almacenamiento: se copian a almacenamiento tipo S3, con un cupo en GB.
  - Enviar archivos está permitido en todos los planes.
- **Notas de voz:** se reproducen en la app.

### 6.5 Vendedores y asignación [decisión del dueño del producto + propuesta aceptada]

- El dueño puede **asignar o reasignar a mano**. Al reasignar se conserva el historial.
- **El vendedor se asigna al cliente** y la venta abierta hereda ese vendedor [mi decisión]. "Vendedor habitual" es el último vendedor asignado.
- **Asignación automática** (se puede apagar). Cada venta nueva va al vendedor con menos ventas abiertas.
  - Si hay empate, la recibe quien lleva más tiempo sin que le toque una.
  - El cliente que regresa vuelve con su vendedor habitual si está disponible.
- **Interruptor de "disponible"** por vendedor. El **dueño decide si entra en el reparto**.
- Con la asignación automática apagada, lo nuevo queda "sin asignar" y el dueño lo reparte desde Hoy.
- **Visibilidad:** el vendedor ve sus clientes y los que están sin asignar. El dueño ve todo.
- **Al activar el primer vendedor**, los clientes existentes se quedan con el dueño [mi decisión].
- **Ecos del celular:** el dueño elige a quién se atribuyen (por defecto, a él mismo).
- En el plan gratuito, la asignación y los reportes por vendedor no se muestran.

### 6.6 Pantallas y navegación [decisión del dueño del producto + propuesta aceptada]

- **Celular y tablet:** barra inferior con **Hoy · Chats · Clientes · Más**.
  - **Hoy** (pantalla de inicio): contadores, "Contestar ya", "Dar seguimiento", "Nuevos" y, con IA, "Listos para comprar". Cada pendiente tiene un botón de acción.
  - **Chats:** lista de conversaciones y la conversación.
  - **Clientes:** pestañas por etapa con su conteo, tarjetas de venta, buscador, y se desliza una tarjeta para cambiarla de etapa.
  - **Más:** reportes, ajustes, vendedores, plan y pagos, ficha del negocio.
- **PC:**
  - **Menú lateral** en lugar de la barra inferior.
  - **Chats en tres columnas** (lista, conversación, panel del cliente).
  - **Clientes como tablero** de columnas con arrastrar y soltar.
  - Reportes y Ajustes como secciones propias.
- **Navegación extensible:** las secciones visibles dependen de los permisos del negocio y de los módulos activos. Un módulo de citas podría agregar "Agenda" (§6.14).
- **PWA instalable** con Web Push. En iPhone, se guía la instalación en la pantalla de inicio.
- **Tiempo real** sin recargar.
- **Diseño visual** con el skill `frontend-design` (§8.7).

### 6.7 Automatizaciones [propuesta aceptada]

**Automatizaciones ya hechas (plan gratuito):**

| # | Disparador | Acción | Ajuste |
|---|---|---|---|
| 1 | Un número nuevo escribe | Crear cliente y venta en "Nuevo" | Siempre activa |
| 2 | Escribe un cliente que regresa, sin venta abierta y fuera de la pausa de 48 h | Abrir venta nueva con su vendedor habitual | — |
| 3 | Se crea una venta nueva | Asignar al vendedor con menos ventas abiertas | Solo con vendedores (Fase 2) |
| 4 | Nadie contesta en X minutos, en horario | "Contestar ya" + notificación push | X (por defecto 30 min) |
| 5 | El cliente no responde en 24 h | Recordatorio de seguimiento en Hoy | Horas |
| 6 | Una venta lleva X días sin moverse | Sugerir marcarla como Perdido | X (por defecto 14 días) |
| 7 | Mensaje fuera de horario | Respuesta automática con texto editable | Texto |

**Editor visual (upgrade):** reglas del tipo "cuando pase X, si se cumple Y, hacer Z", con pasos de espera.

- **Disparadores:** mensaje recibido, cliente nuevo, cambio de etapa, tiempo sin respuesta, venta ganada o perdida, etiqueta agregada, clic en un enlace de origen.
- **Condiciones:** canal, origen, etiqueta, palabra en el mensaje, horario, vendedor, etapa.
- **Acciones:** asignar, mover de etapa, etiquetar, crear recordatorio, enviar mensaje o plantilla, notificar, esperar.

Ambos tipos corren en el **mismo motor**. Reglas de seguridad [mi decisión]:

- Límite de profundidad y de ejecuciones por cliente por hora.
- Un mensaje fuera de la ventana de 24 h exige plantilla.
- Cada ejecución queda registrada.

### 6.8 IA [propuesta aceptada]

1. **Leer al cliente:** cuando la conversación se calma, la IA llena qué busca, la talla o cantidad, el monto estimado y cuándo pasa. También le asigna una temperatura (caliente, tibio o frío) y puede sugerir un cambio de etapa, sin aplicarlo. Alimenta "Listos para comprar" y el filtro "calientes".
2. **Resumen de conversación** (tres líneas).
3. **Resumen del día** para el dueño.
4. **Respuestas sugeridas** (2 o 3 opciones).

Reglas:

- **La IA nunca envía mensajes sola.**
- Se basa en la **ficha del negocio**. Si la ficha está vacía, no se sugieren precios.
- **Cupo:** cada lectura, resumen o tanda de sugerencias cuenta como 1 uso. La lectura ocurre una vez por racha de conversación. Sin cupo, todo funciona igual, pero sin IA.
- **Técnica:** API de Claude con el SDK oficial de Go, salidas estructuradas y caché del prompt. **Modelo pendiente** (§10).

### 6.9 Reportes [propuesta aceptada]

**Básicos (gratis, últimos 30 días):**

- Prospectos nuevos por semana.
- Sin responder ahora.
- Ventas ganadas del mes (cantidad y monto).
- Origen de los clientes.

**Completos (upgrade):**

- Vendedor con más ventas.
- Tiempo de respuesta por vendedor.
- % de leads que compran y caídas por etapa.
- Origen detallado por canal, anuncio y **enlace de origen** (clics → chats → ventas).
- Historial completo con rango de fechas y descarga a Excel.

**Definiciones:**

- **Prospecto nuevo:** cliente creado en el periodo.
- **% de leads que compran:** clientes nuevos con al menos una venta ganada ÷ clientes nuevos.
- **Tiempo de respuesta:** mediana, **contada solo en horario del negocio**.
- **Sin responder:** conversación cuyo último mensaje es del cliente, salvo que esté marcada como atendida o el contacto sea "No es cliente".

**Presentación:** en el celular, tarjetas con la comparación contra la semana anterior; en PC, gráficas y descarga.

### 6.10 Canales y fuentes adicionales (upgrades)

- **Instagram (mensajes directos) y Facebook Messenger:** se conectan con la misma app de Meta, con permisos y revisión adicionales. Llegan a la misma bandeja. Las identidades se unen a mano, salvo que coincida el teléfono [mi decisión].
- **Enlaces de origen para reels de Instagram, TikToks y shorts de YouTube** [decisión del dueño del producto]:
  - El dueño crea un enlace por pieza de contenido (por ejemplo, "Reel botas escolares", "TikTok descuento de diciembre").
  - El enlace apunta a un dominio de la plataforma (`/l/{código}`), registra el clic (fecha, red de origen y tipo de dispositivo, sin datos personales) y redirige a `wa.me/51…` con un mensaje prellenado que incluye el código.
  - Cuando llega el mensaje con el código, el origen del cliente se llena solo.
  - Si el cliente borra el texto, el origen queda para llenarse a mano.
  - Lo interpreté como algo **adicional** a Instagram y Messenger, no como reemplazo [mi decisión].
- **Interfaz común de canales** (recibir, enviar, estados, ventana de atención), definida con el primer canal (WhatsApp, Fase 1).

### 6.11 Panel de administración de la plataforma

- Negocios: estado de conexión, plan y permisos vigentes, uso de IA y almacenamiento.
- Catálogo: productos, precios, duraciones, permisos y promociones.
- Pagos y suscripciones, con conciliación con Mercado Pago.
- Otorgar permisos a mano, con auditoría.
- Métricas globales.

### 6.12 Notificaciones

- **Web Push** para mensajes nuevos, "sin responder" vencido, recordatorios y asignaciones. Cada usuario elige cuáles recibe.
- **Correo** para eventos de cuenta: desconexión, vencimientos, pagos y recuperación de contraseña.

### 6.13 Landing page pública [decisión del dueño del producto]

- **Contenido:** qué hace el producto, todos los servicios (WhatsApp, vendedores, IA, reportes, canales, enlaces de origen, almacenamiento, editor), **planes y precios en soles leídos del catálogo** (§6.1), preguntas frecuentes y botón "Crear cuenta gratis".
- **Contacto por WhatsApp** de la propia plataforma, atendido con el propio producto.
- **Páginas legales:** política de privacidad, términos y eliminación de datos. Son requisito de Meta, así que la política de privacidad debe publicarse antes de iniciar la revisión de Tech Provider. Al principio puede ser una página estática provisional.
- **Rápida y optimizada para buscadores:** se genera como HTML estático y se diseña con `frontend-design`.

### 6.14 Crecimiento con módulos por giro [decisión del dueño del producto]

- El producto debe poder sumar módulos para otros negocios pequeños: **agenda de citas** (peluquerías, clínicas de barrio, clases particulares), entre otros.
- **Requisitos que el diseño cumple desde ahora:**
  - Cada módulo es independiente (§7.2).
  - La navegación y las funciones dependen de los permisos y del giro (§6.6).
  - Los módulos se comunican por eventos. Por ejemplo, un módulo de citas reaccionaría a `mensaje.recibido` y publicaría `cita.creada`, que el CRM podría usar como origen o etapa.
- El módulo de citas no está en las fases actuales. Queda como **Fase 7** tentativa (§9) y tendrá su propio diseño.

## 7. Arquitectura técnica

### 7.1 Procesos (salen del mismo repositorio)

| Proceso | Responsabilidad |
|---|---|
| `receptor` | Recibe webhooks de Meta y Mercado Pago y los clics de enlaces de origen. Verifica la firma, guarda el payload crudo en una tabla de entrada (idempotente por id externo), registra el evento en el outbox y responde 200 de inmediato. Sin lógica de negocio. Al menos 2 réplicas. |
| `api` | API HTTP de la app y de la landing, autenticación, tiempo real (WebSocket) y Embedded Signup. Sin estado. |
| `workers` | Procesamiento asíncrono: despachador de eventos, tareas programadas, envío saliente, IA, descarga de archivos, notificaciones, vencimientos y proyecciones de reportes. |

### 7.2 Estructura del backend y módulos [decisión del dueño del producto]

```
backend/
├── cmd/                 # puntos de entrada: api, receptor, workers, migrate (raíz de composición)
├── internal/
│   ├── platform/        # infraestructura compartida: config, base de datos, transacciones, servidor HTTP,
│   │                    #   bus de eventos, tareas programadas, cifrado, logs
│   ├── modules/         # dominios de negocio (uno por carpeta)
│   ├── workers/         # procesamiento asíncrono: ciclos del despachador y del planificador,
│   │                    #   registro de manejadores de cada módulo
│   └── shared/          # elementos compartidos: errores, notificaciones, contratos de eventos y
│                        #   transacciones, contexto de autenticación
├── migrations/          # migraciones SQL versionadas
├── tests/               # pruebas de arquitectura, integración, extremo a extremo de la API y adversariales
├── api/                 # contrato OpenAPI de la API HTTP
└── (Dockerfile, .dockerignore, Makefile, configuración de lint, etc.)
```

**Capas de cada módulo** (`internal/modules/<módulo>/`) [decisión del dueño del producto]:

- `domain/`: reglas del negocio, entidades, interfaces (puertos) y modelos.
- `application/`: casos de uso y orquestación del negocio.
- `infrastructure/`: acceso a PostgreSQL (y más adelante Redis u otros) y clientes de servicios externos.
- `delivery/`: HTTP, DTOs, rutas y entrada de solicitudes, incluidos los **manejadores de eventos** como punto de entrada asíncrono [mi decisión].

**Flujo y reglas de dependencia (sin dependencias cruzadas):**

```
delivery ──► application ──► domain ◄── infrastructure
```

| Regla | Detalle |
|---|---|
| R1 | Un módulo **nunca** importa otro módulo. |
| R2 | `domain` no importa `application`, `infrastructure`, `delivery` ni `platform`. Solo la biblioteca estándar y `shared`. |
| R3 | `application` importa solo `domain` del mismo módulo y `shared`. |
| R4 | `infrastructure` no importa `delivery`. |
| R5 | `platform` y `shared` no importan `modules`. |
| R6 | `shared` no importa `platform`. |
| R7 | Solo `cmd/` y `internal/workers/` conectan módulos entre sí (raíz de composición). |
| R8 | Ningún paquete fuera de `tests/` importa librerías de pruebas con contenedores (`github.com/testcontainers/...`). |

Las reglas se verifican con una **prueba de arquitectura en el pipeline**.

**Comunicación entre módulos** [mi decisión, para cumplir R1]:

- **Asíncrona por eventos** (lo normal). El módulo publica un evento y los interesados reaccionan.
- **Síncrona por puertos.** Si un caso de uso necesita algo de otro módulo, define una interfaz en su propia capa `application`. La raíz de composición (`cmd/`) la implementa con un adaptador que llama al caso de uso del otro módulo.
- **Transacciones:** todos los repositorios toman la transacción del contexto. Así, un caso de uso que atraviesa módulos por puertos es atómico.

**Lista de módulos:**

| Módulo | Responsabilidad | Fase |
|---|---|---|
| `auth` | Registro, ingreso, sesiones, cierre de sesión, recuperación de contraseña, middleware de sesión | 0 |
| `users` | Usuarios y perfil | 0 |
| `organizations` | Negocio (giro, zona horaria, horario de atención, ajustes), membresías y roles, ficha del negocio (Fase 3) | 0 |
| `channels` | Interfaz común de canales, WhatsApp Cloud API, Embedded Signup, plantillas, webhooks de Meta, estado de conexión. Instagram y Messenger en la Fase 5 | 1 |
| `conversations` | Bandeja, mensajes, ventana de 24 h, sin responder y atendido, archivos bajo demanda | 1 |
| `leads` | Clientes (personas), identidades por canal, etiquetas, origen, "No es cliente", importación de historial | 1 |
| `sales` | Ventas, etapas y embudo, cliente que regresa, pausa de 48 h, descartar. Asignación en la Fase 2 | 1 |
| `reminders` | Recordatorios y seguimientos | 1 |
| `automations` | Motor de reglas y automatizaciones ya hechas. Editor visual en la Fase 6 | 1 |
| `reports` | Proyecciones propias a partir de eventos. Básicos en la Fase 1, completos en la Fase 4 | 1 |
| `billing` | Catálogo (lectura pública para la landing en la Fase 1), compras, suscripciones, permisos y Mercado Pago (Fase 2) | 1–2 |
| `media` | Almacenamiento de archivos (upgrade) | 2 |
| `admin` | Panel del operador | 2 |
| `ai` | Lectura, resúmenes, sugerencias y cupos | 3 |
| `links` | Enlaces de origen (reels, TikToks, shorts) | 5 |
| `appointments` | Agenda de citas (módulo por giro, tentativo) | 7 |

**En `shared/`:** `errors` (errores de dominio y sus tipos), `events` (contrato `Event` y `Publisher`), `tx` (contrato de transacción), `authctx` (principal autenticado en el contexto) y `notifications` (Web Push y correo).

**Hoy:** el frontend la compone a partir de los endpoints de `conversations`, `reminders` y `sales`. No es un módulo del backend [mi decisión].

### 7.3 Eventos sin RabbitMQ (por ahora)

- **Contrato** en `shared/events`: `Event{ID, Type, OrganizationID, PartitionKey, OccurredAt, Payload}` y `Publisher.Publish(ctx, ...Event)`.
- **Implementación inicial en PostgreSQL** (`platform/eventbus`):
  1. `Publish` escribe en la tabla `outbox_events` **dentro de la misma transacción** del cambio de estado.
  2. El despachador (en `workers`) reparte cada evento creando una entrega por manejador suscrito (`event_deliveries`, única por evento y manejador).
  3. Las entregas se toman con `FOR UPDATE SKIP LOCKED`.
  4. Si falla, se reintenta con espera creciente. Al agotar los intentos pasa a "muerta" y genera una alerta.
- **Orden por partición:** una entrega no se procesa mientras exista una entrega anterior pendiente del mismo manejador y la misma `PartitionKey`. Por ejemplo, la conversación, para que los mensajes de un chat se procesen en orden.
- **Manejadores idempotentes:** se puede recibir un evento dos veces.
- **Tareas programadas** (`platform/jobs`): tabla `scheduled_jobs` con `run_at`, clave de deduplicación y toma con `SKIP LOCKED`. Las tareas periódicas usan un bloqueo consultivo de Postgres para correr en una sola instancia.
- **RabbitMQ después:** el `Publisher` sigue escribiendo en el outbox y un relé publica en RabbitMQ. El reparto, la toma y los reintentos pasan a colas de RabbitMQ. Los módulos no cambian.
- **Catálogo inicial de eventos:** `mensaje.recibido`, `mensaje.enviado`, `mensaje.estado_actualizado`, `mensaje.eco_celular`, `cliente.creado`, `venta.creada`, `venta.etapa_cambiada`, `venta.asignada`, `venta.ganada`, `venta.perdida`, `venta.descartada`, `conversacion.sin_respuesta_vencida`, `recordatorio.vencido`, `canal.conectado`, `canal.desconectado`, `pago.aprobado`, `pago.fallido`, `permiso.otorgado`, `permiso.por_vencer`, `permiso.vencido`, `ia.lectura_completada`, `enlace.clic`, `organizacion.creada`.

### 7.4 Datos y multiempresa

- **Una base PostgreSQL.** Cada tabla de negocio lleva `organization_id`, con **Row Level Security**.
  - La transacción fija `app.organization_id` y las políticas filtran por él.
  - Una función SQL común aplica la política estándar a cada tabla nueva.
- Las tablas globales (usuarios, sesiones, catálogo, outbox) no llevan RLS por organización. Las toca solo su módulo.
- **Migraciones** SQL versionadas en `backend/migrations/`.

### 7.5 Integraciones externas

- **Meta Graph API:** Embedded Signup v4, mensajes y plantillas, archivos y webhooks (`messages`, `smb_message_echoes`, `history`, `smb_app_state_sync`, `account_update`, estados).
- **Mercado Pago Perú:** preferencias, preapproval y webhooks.
- **Anthropic API (Claude):** solo desde `workers`.
- **Almacenamiento** compatible con S3, **Web Push** (VAPID) y **correo** transaccional.
- Cada integración vive detrás de una interfaz y tiene un **servidor falso** para las pruebas de integración.

### 7.6 Frontend

- `frontend/` con dos aplicaciones [mi decisión]:
  - `app`: la PWA. React, TypeScript, Tailwind y Vite.
  - `landing`: React renderizado a HTML estático. Fase 1.
- Diseño pensado primero para el celular, con celular, tablet y PC como objetivos de igual importancia.
- **Tiempo real** por WebSocket desde la `api`.
- **Textos en español de Perú**, preparados para traducción.

### 7.7 Seguridad y privacidad

- Tokens de Meta cifrados (AES-GCM, con la clave fuera de la base).
- Firma verificada en todos los webhooks.
- **Sesiones** con cookie httpOnly, Secure y SameSite=Lax; el token se guarda con hash.
- **Contraseñas** con argon2id. Límite de intentos de ingreso.
- Roles dueño, vendedor y operador. Autorización en la `api`, además de RLS.
- **Ingreso con correo y contraseña** [mi decisión].
- **Ley 29733:** política de privacidad, derechos ARCO, exportación y eliminación de datos.
- Auditoría de acciones sensibles.

### 7.8 Hosting y operación

- Contenedores para todos los procesos. `docker compose` local con PostgreSQL y Mailpit (correo de prueba).
- **Ambientes:** `local`, `staging` (desde `dev`) y `producción` (desde `main`).
- **Proveedor por decidir.** Sugerencia: VPS + PostgreSQL administrado con respaldos y restauración probada + almacenamiento S3.
- **Observabilidad:**
  - Logs estructurados con id de organización y de evento.
  - Métricas de entregas pendientes y muertas.
  - Alertas por webhooks fallidos, entregas atascadas y desconexiones masivas.

### 7.9 Camino a microservicios

Como los módulos no se importan entre sí ni comparten tablas, separar uno consiste en:

1. Moverlo a su propio despliegue.
2. Darle su propio esquema.
3. Cambiar sus adaptadores de puertos por llamadas HTTP.
4. Conectar el bus de eventos a RabbitMQ.

Los candidatos naturales son `channels` (con el receptor), `ai` y `reports`.

## 8. Proceso de desarrollo [decisión del dueño del producto]

### 8.1 Ramas y espacios de trabajo

- **`main`:** producción. Solo recibe merges desde `dev`.
- **`dev`:** integración; se despliega a staging.
- **`feature/<nombre>`:** una por funcionalidad, creada desde `dev`, en su **worktree aislado** (skill `using-git-worktrees`, `.worktrees/` ignorado por git).
- Los PR van de `feature/*` → `dev` y, para liberar, de `dev` → `main`. `main` y `dev` están protegidas.

### 8.2 Desarrollo guiado por especificaciones (SDD)

Desde el 2026-12-01, toda funcionalidad sigue **Spec-Driven Development** con el plugin `sdd`. El orden de etapas es:

1. `/sdd:specify`
2. `/sdd:clarify`
3. `/sdd:ux-flows` (si tiene interfaz)
4. `/sdd:design`
5. `/sdd:sequences`
6. `/sdd:data-model`
7. `/sdd:api`
8. `/sdd:screens` (si tiene interfaz)
9. `/sdd:tasks`
10. `/sdd:plan-tests`
11. `/sdd:implement`
12. `/sdd:review`
13. `/sdd:ship`

Los documentos de cada funcionalidad viven en `docs/features/<slug>/`. El flujo completo está en `docs/process/flujo-de-trabajo.md`.

### 8.3 Pipeline (QA automatizado)

Se ejecuta **localmente con `make ci` antes de cualquier push o PR**, y otra vez en GitHub Actions. Etapas:

1. Formato y lint: Go (`gofmt`, `go vet`, golangci-lint) y frontend (ESLint y verificación de tipos).
2. **Prueba de arquitectura** (reglas R1–R7 de §7.2).
3. Pruebas unitarias de Go y del frontend.
4. Pruebas de integración de Go contra PostgreSQL real en contenedores (testcontainers), con servidores falsos de Meta, Mercado Pago y Claude.
5. **Pruebas de RLS:** ningún negocio ve filas de otro.
6. Prueba de contrato: las rutas registradas coinciden con `backend/api/openapi.yaml`.
7. Pruebas de extremo a extremo (Playwright) en tamaños de celular, tablet y PC.
8. Compilación de contenedores.

Nunca se hace push ni PR con el pipeline en rojo.

### 8.4 Regla sobre las pruebas

- **Ningún agente modifica ni elimina pruebas existentes sin preguntar antes al dueño del producto.**
- Agregar pruebas nuevas está permitido.

### 8.5 Pruebas adversariales (antes de cada PR)

Otro agente, con contexto limpio, recibe los documentos de la funcionalidad (`spec.md`, `sad.md`, `tasks.json`) y el diff. Corre después de `/sdd:review` y antes de `/sdd:ship`. Intenta romper el cambio con:

- Entradas inválidas o extremas.
- Webhooks duplicados o desordenados.
- Fugas entre negocios.
- Carreras de concurrencia.
- Permisos que vencen a mitad de una operación.
- La ventana de 24 h.
- Zonas horarias y horario del negocio.
- Emojis y textos raros.
- Archivos grandes o corruptos.

Escribe pruebas nuevas en `backend/tests/adversarial/<feature>/` o en `frontend/<app>/tests/adversarial/<feature>/`, las ejecuta y entrega un reporte.

- Se corrige el código, no las pruebas.
- El PR incluye el reporte y el resultado del pipeline.
- El protocolo y el prompt del agente viven en `docs/process/adversarial-testing.md`.

### 8.6 QA manual y liberaciones

- Staging con un número de prueba real (coexistencia) y Mercado Pago en sandbox.
- Lista de verificación manual por fase, recorrida en celular, tablet y PC antes de pasar `dev` → `main`.

### 8.7 Interfaces

- **Toda interfaz se diseña y construye con el skill `frontend-design`**, incluida la landing.
- La identidad visual se define en la Fase 0 para negocios de barrio peruanos.

### 8.8 Planificación

- La **lista de módulos y eventos** está en `docs/superpowers/plans/2026-11-30-plan-maestro.md`.
- El **orden de trabajo vivo** está en `docs/roadmap.md`, que genera `/sdd:roadmap` con este documento como fuente.
- El **mapa de la arquitectura existente** está en `docs/architecture-map.md`, que genera `/sdd:survey`.
- **Cada funcionalidad** se especifica, diseña y divide en tareas con las etapas de `sdd`, en `docs/features/<slug>/`.

## 9. Hoja de ruta

**En paralelo desde el día 1:** publicar la política de privacidad (página provisional) e iniciar el trámite de Tech Provider con Meta. Verificar en sandbox lo pendiente de Mercado Pago Perú.

| Fase | Contenido | Entrega |
|---|---|---|
| **0. Cimientos** | Estructura del repo y del backend, prueba de arquitectura, `make ci` y GitHub Actions, PostgreSQL + migraciones + RLS, bus de eventos y tareas en Postgres, módulos `auth`, `users` y `organizations`, contrato OpenAPI, frontend `app` con identidad visual y estructura (barra inferior o menú lateral, PWA), protocolo adversarial. | Un negocio se registra, entra y ve la app vacía en celular, tablet y PC. Pipeline en verde. |
| **1. Núcleo gratuito** | `channels` (WhatsApp con coexistencia, Embedded Signup v4, historial, plantillas fijas, webhooks, desconexión), `conversations`, `leads`, `sales`, `reminders`, `automations` (ya hechas 1, 2, 4, 5, 6 y 7), Hoy, Web Push, `reports` básicos, catálogo público y **landing** con páginas legales. | **Beta cerrada en Perú con el plan gratuito.** |
| **2. Cobros y vendedores** | `billing` completo con Mercado Pago, `admin`, vendedores, asignación (automatización 3), atribución de ecos, `media`. | Se cobra por vendedores y almacenamiento. |
| **3. IA** | `ai`, ficha del negocio, "Listos para comprar". | Upgrade de IA. |
| **4. Reportes completos** | Reportes por vendedor, tiempos, conversión, origen detallado, Excel. | Upgrade de reportes. |
| **5. Canales y fuentes** | Instagram, Messenger y `links` (enlaces de origen para reels, TikToks y shorts). | Upgrades de canales y enlaces. |
| **6. Editor visual** | Constructor visual sobre el motor de automatizaciones. | Upgrade del editor. |
| **7. Citas (tentativa)** | `appointments`, primer módulo por giro. Tendrá su propio diseño. | Upgrade por giro. |

## 10. Decisiones pendientes del dueño del producto

1. **Modelo de IA (Fase 3).** Por defecto, Claude Opus 5.5 ($4 / $20 por millón de tokens). Alternativas: Sonnet 5.5 ($2 / $10) y Haiku 5.5 ($0.10 / $0.50). Costo estimado por uso (~2,000 tokens de entrada y ~300 de salida):
   - Opus 5.5: ~US$0.014.
   - Sonnet 5.5: ~US$0.007.
   - Haiku 5.5: ~US$0.00035.

   Medir la calidad en conversaciones reales antes de elegir.
2. **Precios en soles y cupos (Fase 2):** precio por vendedor, cada upgrade, duraciones del pago único, cupo de IA gratuito (se propuso 20 al mes), GB de almacenamiento y días de gracia.
3. **Método de pago en Meta para el plan gratuito**, si Meta lo exige.
4. **Hosting** (antes de staging, al final de la Fase 0).
5. **Comprobantes electrónicos SUNAT** de la plataforma por las ventas a sus clientes: cómo se emitirán fuera del sistema (proveedor externo o manual).

## 11. Lo que queda a criterio del constructor

- Librerías de Go (dentro de las elegidas en el plan) y de React.
- Esquema detallado de tablas, nombres de manejadores y tareas.
- Diseño visual final, con `frontend-design`.
- Cuándo ofrecer la transcripción de notas de voz (sugerido como parte del upgrade de IA).

## 12. Decisiones que tomé yo (revisar)

- Etapas del embudo fijas para todos los negocios.
- Una sola venta abierta por cliente. El vendedor se asigna al cliente y la venta lo hereda.
- Al activar el primer vendedor, los clientes existentes se quedan con el dueño.
- Pausa de 48 h tras cerrar una venta antes de abrir otra automáticamente.
- Marca "No es cliente" y acción "Marcar como atendido". Las reacciones no cuentan como sin responder.
- Reglas de importación del historial.
- Plantillas: juego fijo de la plataforma. Los vendedores pueden enviarlas por defecto.
- Unión manual de identidades entre canales, salvo que coincida el teléfono.
- Límites del motor de automatizaciones y registro de ejecuciones.
- Enlaces de origen como algo adicional a Instagram y Messenger, no como reemplazo.
- Los manejadores de eventos viven en `delivery` de cada módulo. La comunicación síncrona entre módulos va por puertos con adaptadores en `cmd/`.
- Hoy se compone en el frontend.
- Frontend con dos aplicaciones (`app` y `landing`) dentro de `frontend/`.
- Ingreso con correo y contraseña.
- Valores por defecto: 30 min para "sin responder", 14 días para "venta estancada", 48 h de pausa.
