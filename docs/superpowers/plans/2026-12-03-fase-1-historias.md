# Fase 1 (núcleo gratuito): historias

- **Fecha:** 2026-12-03
- **Estado:** propuesta, pendiente de aprobación del dueño del producto. Ya incorpora sus decisiones del 2026-12-03.
- **Fuentes:**
  - Diseño: `docs/superpowers/specs/2026-11-30-wa-crm-design.md`, §6.2 a §6.13 y §9.
  - Plan maestro: `docs/superpowers/plans/2026-11-30-plan-maestro.md`, §1 y §2.
  - Roadmap: `docs/roadmap.md`, pasos 5 a 12.
- **Cómo se usa:**
  - El backlog sale de `/backlog`, y cada historia está escrita con el formato de `/story`.
  - Justo antes de construir una historia, se vuelve a refinar con `/story` y el dueño del producto la aprueba.
  - Cada historia sigue el flujo de siempre (`docs/process/flujo-de-trabajo.md`): TDD, `make ci` en verde, pruebas adversariales y PR hacia `dev`.
- **Lo que falta saber** está en "Preguntas abiertas", al final. No lo inventé: cada pregunta indica la historia que bloquea.

---

## Contexto

**NIMBRA** (lema: *Conecta. Organiza. Crece.*) es un CRM de WhatsApp para negocios de barrio en Perú. Esta fase cubre su plan gratuito:

- El dueño conecta su WhatsApp Business sin dejar de usar el celular.
- Cada persona que escribe queda como cliente, con su venta en un embudo.
- Hoy le dice al dueño qué hacer.

La fase termina en una **beta cerrada en Perú**.

## Decisiones del dueño del producto (2026-12-03)

| Tema | Decisión |
|---|---|
| Nombre | **NIMBRA**, con el lema "Conecta. Organiza. Crece." |
| Ícono | `logo-N-de-crecimiento-y-chat.png`, en la raíz del repositorio (1254×1254). Es una N añil con una burbuja de chat y una flecha amarilla de crecimiento. |
| Planes y precios | Gratis y tres planes de pago. Están en "Planes y precios". |
| Textos de las plantillas | Los propongo yo, cubriendo todas las situaciones. Están en el Anexo A. |
| Importación del historial | Las reglas acordadas en el diseño §6.2. |
| Modelo de cliente y venta | El del diseño §6.3, ya decidido: una venta abierta por cliente, etapas fijas y pausa de 48 h. |
| Hosting | No habrá por ahora. |
| Aviso de los 14 días | Se cuentan los mensajes enviados desde el celular, y además se agrega un recordatorio. Ver la historia 7. |
| Ley 29733 | Exportar y eliminar datos entra en esta fase. Ver la historia 17. |

### Lo que implica no tener hosting

- **Desarrollo:** sigue igual. Todas las pruebas usan un servidor falso de Meta.
- **Revisión de Meta:**
  - Para iniciar la revisión de Tech Provider (D8), Meta exige la política de privacidad publicada en una URL pública.
  - Sin hosting, ese trámite, que tarda semanas, no puede empezar.
  - Ver la sugerencia de la historia 3.
- **Pruebas con un número real** (QA en staging, diseño §8.6) **y beta:** esperan al hosting, porque Meta solo envía webhooks a una URL pública con HTTPS.

### Decisiones caras de cambiar que siguen abiertas

- **Dominio:** se registra en Meta junto con la URL de la política de privacidad. Se decide junto con el hosting.
- **Trámites con Meta** (D4, D5 y D8):
  - No bloquean el desarrollo, pero sí la beta.
  - D4 importa en especial para las plantillas: son lo que Meta cobra. Si un negocio no tiene método de pago en Meta, quizás no pueda enviar ninguna.

---

## Planes y precios

Los precios son mensuales, en soles. Cada plan incluye todo lo del plan anterior.

| Plan | Precio al mes | Usuarios incluidos | Agrega |
|---|---|---|---|
| Gratis | S/ 0 | 1 (el dueño) | WhatsApp con un número, Chats, Clientes, Hoy, automatizaciones ya hechas y reportes básicos |
| 30 | S/ 30 | 2 | Reportes completos y almacenamiento de archivos |
| 60 | S/ 60 | 4 | Instagram, Messenger y enlaces de origen |
| 90 | S/ 90 | 6 | IA y editor visual de automatizaciones |

- **Usuario adicional:** S/ 10 al mes en el plan Gratis y S/ 5 al mes en los planes de pago. No hay tope.
- **Usuarios incluidos:** el número cuenta al dueño. Por ejemplo, el plan 30 es el dueño y un vendedor.
- **Cambio frente al diseño §6.1:**
  - Antes, cada upgrade se compraba por separado. Ahora se compran planes escalonados.
  - El mecanismo de permisos con vencimiento no cambia: cada plan otorga los permisos de lo que incluye, y el resto del sistema sigue preguntando "¿este negocio tiene el permiso X vigente?".
- **En la Fase 1:**
  - Los planes solo se **muestran** en la landing.
  - Comprarlos, con pago único o con suscripción, llega en la Fase 2.

---

## Backlog

1. Como dueño del producto, quiero dejar escrito el stack de las piezas nuevas de la Fase 1, para no decidir tecnología a mitad de una historia.
2. Como dueño de un negocio, quiero conectar mi WhatsApp Business y ver en Chats los mensajes que me escriben, para atender desde la app sin dejar de usar mi celular. Requires: #1
3. Como persona con un negocio de barrio, quiero ver qué hace NIMBRA, cuánto cuesta y sus condiciones, para decidir si creo mi cuenta. Requires: #1
4. Como dueño, quiero contestar desde la app, con texto o con una plantilla según la ventana de 24 h, para atender sin tomar el celular. Requires: #2
5. Como dueño, quiero ver qué conversaciones esperan respuesta y desde cuándo, para no dejar a ningún cliente sin contestar. Requires: #4
6. Como dueño, quiero ver los archivos y escuchar las notas de voz que me mandan, y enviar archivos, para atender como en el celular. Requires: #4
7. Como dueño, quiero enterarme si mi WhatsApp se desconecta o está por desconectarse, y poder reconectarlo, para no perder mensajes de clientes. Requires: #2
8. Como dueño, quiero que cada persona que me escribe entre como venta en "Nuevo" y poder moverla por las etapas, para saber quién está por comprar. Requires: #2
9. Como dueño, quiero anotar y etiquetar a mis clientes, saber de dónde vinieron y apartar a quien no es cliente, para ordenar mis chats. Requires: #8
10. Como dueño, quiero que un cliente que vuelve a escribir abra una venta nueva sin que un "gracias" después de comprar me ensucie el embudo, para no perder recompras. Requires: #8
11. Como dueño, quiero traer mis chats de los últimos 6 meses al conectar, para tener en la app a mis clientes de siempre. Requires: #8
12. Como dueño, quiero abrir la app y ver qué tengo que hacer hoy, para no olvidarme de contestar ni de dar seguimiento. Requires: #5, #8
13. Como dueño, quiero recibir avisos en mi celular aunque tenga la app cerrada, para contestar a tiempo. Requires: #12
14. Como dueño, quiero que la app conteste fuera de horario y me avise de las ventas estancadas, para atender bien sin estar pendiente todo el tiempo. Requires: #4, #12
15. Como dueño, quiero ver cómo va mi negocio en los últimos 30 días, para saber si estoy vendiendo más. Requires: #9
16. Como dueño, quiero reconocer NIMBRA en mi celular y en la app, para encontrarla rápido entre mis apps y confiar en ella.
17. Como dueño, quiero descargar los datos de mi negocio y poder borrarlos, o borrar los de un cliente que lo pide, para cumplir la Ley 29733 y tener el control de mi información. Requires: #9

### Cómo encaja con los hitos del plan maestro

| Hito (rama) | Historias |
|---|---|
| `feature/fase1-canal-whatsapp` | 1, 2, 7 |
| `feature/fase1-landing` | 3, 16 (comparten la marca) |
| `feature/fase1-conversaciones` | 4, 5, 6 |
| `feature/fase1-clientes-ventas` | 8, 9, 10, 11 |
| `feature/fase1-hoy-recordatorios` | 12, 13 |
| `feature/fase1-automatizaciones` | 14 |
| `feature/fase1-reportes-basicos` | 15 |
| `feature/fase1-privacidad` (hito nuevo) | 17 |

**Orden sugerido:**

- **Temprano:** las historias 3 y 16, porque la revisión de Meta pide la política de privacidad publicada, el nombre de la app y su ícono de 1024×1024.
- **Antes de la beta:** la historia 17, porque la beta ya tiene negocios con datos reales.

---

## Historias

### 1. Stack de la Fase 1

*Refinada con `/story` y aprobada por el dueño del producto el 2026-12-04.*

#### Historia
Como dueño del producto, quiero dejar escrito el stack de las piezas nuevas de la Fase 1, para no decidir tecnología a mitad de una historia.

#### Criterios de aceptación
- [ ] Dado el stack de la Fase 0, cuando se lee el documento de stack, entonces cada pieza nueva tiene una elección con su porqué: tiempo real, Web Push, landing estática, cliente de la API de Meta, cifrado de tokens y formato de exportación.
- [ ] Dado lo que el documento dice de Meta (versión de la Graph API, Embedded Signup v4 con coexistencia y webhooks de la fase), cuando se compara con la documentación oficial vigente, entonces coincide, con la fecha de la consulta.
- [ ] Dado cada servicio externo nuevo (Meta y Web Push), cuando corren las pruebas, entonces un servidor falso lo reemplaza y `make ci` no sale a internet.

#### Plan
- Partir de lo que el diseño ya fija (VAPID, landing en HTML estático, Embedded Signup v4, AES-GCM) y de lo que el código ya usa.
- **Tiempo real (decisión del dueño del producto, 2026-12-04):** la app consulta cada pocos segundos con TanStack Query, mientras la pantalla está visible. El documento fija el intervalo y registra el cambio frente al diseño §7.6, que pedía WebSocket.
- Verificar en la documentación oficial de Meta la versión vigente y los pasos de alta con coexistencia.
- Elegir cada pieza prefiriendo la biblioteca estándar y lo que ya está en el repositorio, y definir cómo se arma cada servidor falso para las pruebas.
- Escribirlo en un documento corto junto al plan de la fase.

#### Fuera de alcance
- WebSocket: se agrega después, si las consultas periódicas no alcanzan.
- Modelo de IA (D1), Mercado Pago, almacenamiento S3 y hosting.
- Crear la app en Meta for Developers: es parte del trámite D8.

#### Sugerencias (tú decides)
- **Cliente de Meta propio sobre `net/http`:** el backend no usa SDKs, y Meta no publica uno oficial para Go.

---

### 2. Conectar WhatsApp y ver los mensajes que llegan (esqueleto)

*Refinada con `/story` y aprobada por el dueño del producto el 2026-12-04: una sola historia y un solo PR.*

#### Historia
Como dueño de un negocio, quiero conectar mi WhatsApp Business y ver en Chats los mensajes que me escriben, para atender desde la app sin dejar de usar mi celular.

#### Criterios de aceptación
- [ ] Dado un dueño con sesión y sin número conectado, cuando completa "Conectar WhatsApp" con su WhatsApp Business, entonces NIMBRA muestra su número como conectado y él sigue usando WhatsApp en el celular. Si la conexión falla o la cancela, la app se lo dice y puede intentarlo de nuevo.
- [ ] Dado un dueño que responde que usa WhatsApp normal, cuando entra a "Conectar WhatsApp", entonces la app le explica cómo pasarse a WhatsApp Business conservando su número y sus chats, antes de empezar la conexión.
- [ ] Dado un número conectado, cuando una persona le escribe, entonces el mensaje aparece en Chats sin recargar y una sola vez, aunque Meta lo reenvíe. La persona queda como cliente con su teléfono y su nombre de perfil. Si el mensaje no es texto, Chats muestra de qué tipo es (foto, audio…).

#### Plan
- **Receptor:**
  - Responde la verificación de Meta.
  - Comprueba la firma de cada webhook.
  - Guarda el cuerpo crudo una sola vez por id, lo publica al bus y responde de inmediato.
- **`channels`:**
  - Embedded Signup v4 en modo coexistencia: cambia el código por el token cifrado, guarda el número del negocio y suscribe la app a los webhooks.
  - Convierte cada mensaje entrante en "mensaje recibido" del negocio dueño de ese número.
- **`leads` y `conversations`:** `leads` crea el cliente la primera vez que escribe un número; `conversations` guarda el mensaje, y Chats lo trae en su siguiente consulta.
- **App** (con `frontend-design`):
  - "Conectar WhatsApp" en Hoy mientras no haya número, y en Más.
  - La pregunta "¿Usas WhatsApp Business?", con la guía si responde que no.
  - Chats, con la lista y la conversación.
- **Servidor falso de Meta** (intercambio del código, suscripción y webhooks firmados) para las pruebas de integración y e2e. El SDK de Facebook se simula en las e2e.

#### Fuera de alcance
- Contestar (#4), ecos (#5), ver archivos (#6), desconexión (#7), ventas (#8) e historial (#11).
- Más de un número por negocio y números solo de API.
- Probar con Meta real: espera la app de Meta, el hosting y el trámite D8.

#### Sugerencias (tú decides)
- **Clave de partición:** usar la conversación, que el despachador ya soporta, para que los mensajes de un chat se procesen en orden.
- **Puerto del receptor:** quitar el puerto fijo 8081 del compose. Así se pueden levantar las 2 réplicas que pide §7.1.

---

### 3. Landing pública con precios y páginas legales

#### Historia
Como persona con un negocio de barrio, quiero ver qué hace NIMBRA, cuánto cuesta y sus condiciones, para decidir si creo mi cuenta.

#### Criterios de aceptación
- [ ] Dado un visitante en celular o PC, cuando abre la landing, entonces ve:
  - la marca NIMBRA con su lema;
  - qué hace el producto y todos sus servicios;
  - los planes, con su precio mensual en soles, los usuarios que incluye cada uno y lo que agrega, leídos del catálogo;
  - las preguntas frecuentes;
  - el botón "Crear cuenta gratis", que lleva al registro.

  El contenido se lee aunque el navegador no ejecute JavaScript, como le pasa a un buscador.
- [ ] Dado un visitante con dudas, cuando toca el contacto, entonces se abre WhatsApp con el número de la plataforma.
- [ ] Dado cualquiera, incluida la revisión de Meta, cuando abre la política de privacidad, los términos o la página de eliminación de datos, entonces cada una tiene su propia dirección pública y se lee sin iniciar sesión.

#### Plan
- **`billing`:** catálogo público de solo lectura, con los planes de "Planes y precios". Se carga con una migración; el panel del operador para editarlo llega en la Fase 2.
- **Landing:** segunda aplicación de frontend, generada como HTML estático (§6.13) y diseñada con `frontend-design`.
- **Páginas legales:** estáticas y provisionales (§6.13). La de eliminación de datos explica cómo borrar una cuenta o un cliente (#17).
- **Despliegue:** contenedor y ruta en el compose, más la prueba de humo.

#### Fuera de alcance
- Comprar un plan (Fase 2) y el panel del operador.
- Los textos legales definitivos: los redacta el dueño del producto (plan maestro §4).

#### Sugerencias (tú decides)
- **Precios dentro del HTML:** ponerlos en el HTML al construir la landing.
  - **Por qué:** así la landing no necesita el backend, y se puede publicar en un hosting estático gratuito, como GitHub Pages, mientras no haya hosting.
  - **Lo que destraba:** la política de privacidad tendría una URL pública y la revisión de Meta podría empezar ya.

---

### 4. Contestar desde la app

#### Historia
Como dueño, quiero contestar desde la app, con texto o con una plantilla según la ventana de 24 h, para atender sin tomar el celular.

#### Criterios de aceptación
- [ ] Dado una conversación con la ventana de 24 h abierta, cuando el dueño escribe y envía, entonces el mensaje aparece al instante, y su estado pasa por enviado, entregado y leído sin recargar.
- [ ] Dado una conversación con la ventana cerrada, cuando el dueño quiere escribir, entonces:
  - la app le avisa que la ventana está cerrada;
  - le ofrece "Elige una plantilla", con el aviso "Este mensaje tiene costo: Meta se lo cobra a tu negocio.";
  - solo muestra plantillas aprobadas por Meta;
  - los datos de la plantilla vienen llenos con los del cliente y su venta, y el dueño puede corregirlos antes de enviar.
- [ ] Dado un mensaje que Meta no entrega, cuando falla, entonces queda marcado como fallido, con el motivo en palabras simples.

#### Plan
- **`channels`:**
  - Envío por la API de Meta.
  - Registro del juego fijo de plantillas (Anexo A) en la cuenta de cada negocio al conectar, y seguimiento de su estado.
  - Estados de entrega, a partir de los webhooks.
- **`conversations`:**
  - Ventana de 24 h por conversación, y mensaje saliente con su estado.
  - Las respuestas con botón llegan como mensajes del cliente y vuelven a abrir la ventana.
- **Envío:** asíncrono, en `workers`, con los reintentos del bus.
- **App** (con `frontend-design`): caja de texto, estado de cada mensaje y selector de plantillas agrupadas por situación.

#### Fuera de alcance
- Plantillas propias del dueño.
- El ajuste de si los vendedores pueden enviar plantillas (Fase 2).
- Enviar archivos (#6) y mensajes automáticos (#14).

---

### 5. Saber qué falta contestar

#### Historia
Como dueño, quiero ver qué conversaciones esperan respuesta y desde cuándo, para no dejar a ningún cliente sin contestar.

#### Criterios de aceptación
- [ ] Dado una conversación cuyo último mensaje es del cliente, cuando el dueño mira Chats, entonces la ve marcada "sin responder", con el tiempo que lleva esperando, y el filtro "Sin responder" la incluye.
- [ ] Dado que el dueño contesta desde la app o desde el celular, cuando llega su respuesta, entonces la conversación deja de estar sin responder. Lo enviado desde el celular aparece en la conversación marcado "desde el celular".
- [ ] Dado una conversación sin responder, cuando el dueño toca "Marcar como atendido", entonces sale de "Sin responder" sin enviar nada. Además, una reacción del cliente nunca hace que una conversación quede sin responder.

#### Plan
- **`channels`:** convierte los ecos del celular en "eco del celular".
- **`conversations`:**
  - Guarda los ecos como mensajes del negocio.
  - Calcula "sin responder": el último mensaje es del cliente, salvo que la conversación esté marcada como atendida o el contacto sea "No es cliente".
- **App:** antigüedad junto a cada conversación, filtro "Sin responder" y botón "Marcar como atendido".

#### Fuera de alcance
- A quién se atribuyen los ecos (Fase 2).
- "Contestar ya" según el tiempo que pasa (#12).

---

### 6. Archivos y notas de voz

#### Historia
Como dueño, quiero ver los archivos y escuchar las notas de voz que me mandan, y enviar archivos, para atender como en el celular.

#### Criterios de aceptación
- [ ] Dado un mensaje con foto, video o documento, cuando el dueño lo abre, entonces la app lo muestra. Si Meta ya no lo conserva, muestra "Archivo no disponible", con la opción de activar el almacenamiento.
- [ ] Dado una nota de voz, cuando el dueño la toca, entonces se reproduce dentro de la app.
- [ ] Dado una conversación con la ventana abierta, cuando el dueño adjunta un archivo, entonces se envía y muestra su estado como cualquier otro mensaje.

#### Plan
- **`channels`:**
  - Descarga cada archivo desde Meta al abrirlo, porque las URLs de Meta caducan en minutos.
  - Sube a Meta los archivos que se envían.
- **`conversations`:** guarda la referencia del archivo, no el archivo.
- **api:** entrega el archivo a la app al abrirlo, sin guardarlo.
- **App** (con `frontend-design`): visor de imagen, video y documento, y reproductor de notas de voz.

#### Fuera de alcance
- Guardar archivos: es parte del plan 30 y se compra en la Fase 2.
- Transcribir notas de voz (Fase 3).

---

### 7. Estado de la conexión

#### Historia
Como dueño, quiero enterarme si mi WhatsApp se desconecta o está por desconectarse, y poder reconectarlo, para no perder mensajes de clientes.

#### Criterios de aceptación
- [ ] Dado un número que Meta desconecta, cuando el dueño abre NIMBRA, entonces ve un aviso fijo con el botón "Reconectar". Además, recibe un correo.
- [ ] Dado un dueño que toca "Reconectar", cuando termina la conexión, entonces el aviso desaparece, y sus clientes, chats y ventas siguen ahí.
- [ ] Dado un número que lleva 10 días sin ningún mensaje enviado desde el celular del negocio, cuando el dueño abre NIMBRA, entonces ve el aviso "Abre WhatsApp en tu celular para no desconectarte". El aviso desaparece en cuanto llega un mensaje enviado desde el celular.

#### Plan
- **`channels`:**
  - Lee los webhooks de cambios de cuenta y publica "canal desconectado" o "canal conectado".
  - Guarda la hora del último eco del celular.
- **Correo:** con el remitente SMTP que ya existe desde la Fase 0.
- **Aviso de los 10 días:** una tarea periódica.
- **Recordatorio:** cuando exista Hoy (#12), el aviso también aparece allí como recordatorio, y llega como notificación push (#13).
- **App** (con `frontend-design`): aviso fijo en todas las pantallas.

**Por qué se cuentan los ecos:**
- Meta desconecta el número si la app WhatsApp Business del celular pasa unos 14 días sin abrirse.
- NIMBRA es web y no puede saber si esa app se abrió. Lo único que ve es cuándo llegan mensajes enviados desde el celular.
- Por eso, a quien abre WhatsApp pero no escribe le puede llegar el aviso aunque no corra riesgo.

#### Fuera de alcance
- Las alertas del operador por desconexiones masivas (§7.8).

---

### 8. Embudo de ventas

#### Historia
Como dueño, quiero que cada persona que me escribe entre como venta en "Nuevo" y poder moverla por las etapas, para saber quién está por comprar.

#### Criterios de aceptación
- [ ] Dado un número que escribe por primera vez, cuando llega su mensaje, entonces queda un cliente con una venta en "Nuevo". Chats muestra la etapa junto a la conversación y permite filtrar por etapa.
- [ ] Dado el dueño en Clientes, cuando abre la pantalla, entonces ve las ventas por etapa, con su conteo: en pestañas en el celular y la tablet, y como tablero en la PC. Para cambiar una venta de etapa puede:
  - deslizar su tarjeta;
  - arrastrarla, en la PC;
  - usar la franja superior de la conversación, donde también edita qué busca el cliente y el monto estimado.
- [ ] Dado una venta que pasa a Ganado o a Perdido, cuando el dueño la mueve, entonces la app le pide el monto final (opcional) o el motivo de la pérdida, y la venta deja de estar abierta.

#### Plan
- **`sales`:**
  - Venta con etapas fijas, una sola abierta por cliente y la fecha de cada cambio de etapa.
  - Publica los eventos de venta.
- **Automatización 1 (siempre activa):** un número nuevo crea el cliente y su venta en "Nuevo".
- **`conversations`:** guarda su propia copia de la etapa, para pintar la lista sin leer `sales` (plan maestro §1).
- **App** (con `frontend-design`): Clientes (pestañas y tablero), franja de la venta en la conversación, y diálogos de Ganado y Perdido.

#### Fuera de alcance
- Cliente que regresa y descartar (#10).
- Asignación a vendedores (Fase 2).
- Sugerencia de Perdido (#14).

#### Sugerencias (tú decides)
- Implementar la automatización 1 como una reacción directa al cliente creado. El motor de reglas llega en la historia 14; construirlo antes no da nada que el dueño vea.

---

### 9. Ficha del cliente

#### Historia
Como dueño, quiero anotar y etiquetar a mis clientes, saber de dónde vinieron y apartar a quien no es cliente, para ordenar mis chats.

#### Criterios de aceptación
- [ ] Dado un cliente, cuando el dueño abre su ficha, entonces:
  - ve y edita su nombre, sus etiquetas libres y sus notas;
  - ve su historial de conversaciones y de compras.

  Además, lo encuentra con el buscador de Clientes.
- [ ] Dado un cliente que llegó por un anuncio Click-to-WhatsApp, cuando escribe, entonces su origen se llena solo. Si no llegó por un anuncio, el dueño elige el origen a mano.
- [ ] Dado un contacto marcado "No es cliente", cuando escribe, entonces su mensaje llega a Chats, pero no abre una venta, no entra a "Sin responder" ni a Hoy y no cuenta en los reportes.

#### Plan
- **`leads`:**
  - Etiquetas, notas y la marca "No es cliente".
  - Origen: se lee de los datos de referencia del anuncio, que vienen en el mensaje.
  - Publica "cliente actualizado".
- **`conversations` y `sales`:** reaccionan a la marca "No es cliente".
- **App** (con `frontend-design`): ficha del cliente (en la PC, es el panel derecho de Chats) y buscador.

#### Fuera de alcance
- Unir identidades de varios canales y enlaces de origen (Fase 5).
- Vendedor del cliente (Fase 2).
- Eliminar un cliente (#17).

---

### 10. Cliente que regresa

#### Historia
Como dueño, quiero que un cliente que vuelve a escribir abra una venta nueva sin que un "gracias" después de comprar me ensucie el embudo, para no perder recompras.

#### Criterios de aceptación
- [ ] Dado un cliente sin venta abierta y fuera de la pausa de 48 h, cuando escribe, entonces se abre una venta en "Nuevo", marcada "cliente que regresa".
- [ ] Dado un cliente cuya venta se ganó, se perdió o se descartó hace menos de 48 h, cuando escribe, entonces no se abre una venta nueva, pero el dueño puede abrirla con "Nueva venta".
- [ ] Dado una venta de un cliente que regresa cuyo mensaje no era de compra, cuando el dueño la descarta, entonces sale de las ventas abiertas y no cuenta como perdida.

#### Plan
- **`sales`:**
  - Regla del cliente que regresa (automatización 2), que reacciona al mensaje recibido.
  - Pausa de 48 h desde el cierre.
  - Estado "descartada" y "Nueva venta" a mano.
- **App:** marca "cliente que regresa" y botones "Descartar" y "Nueva venta".

#### Fuera de alcance
- Devolver al cliente a su vendedor habitual (Fase 2).

---

### 11. Importar el historial

#### Historia
Como dueño, quiero traer mis chats de los últimos 6 meses al conectar, para tener en la app a mis clientes de siempre.

#### Criterios de aceptación
- [ ] Dado un dueño que acaba de conectar su número, cuando termina la conexión, entonces la app le ofrece importar los últimos 6 meses y le avisa que solo puede hacerlo en las primeras 24 h. Pasado ese plazo, ya no se ofrece.
- [ ] Dado que el dueño acepta, cuando termina la importación, entonces aparecen como clientes solo los contactos con los que tuvo conversación, cada uno con sus mensajes y con el nombre de su libreta de contactos, si lo tiene.
- [ ] Dado un cliente importado, cuando el dueño mira Clientes, Chats y Hoy, entonces el cliente no tiene venta abierta, y su chat no aparece en "Sin responder" ni en Hoy.

#### Plan
- **`channels`:** inicia la sincronización y convierte los webhooks de historial y de contactos.
- **`leads`:** crea clientes solo para los contactos con conversación, y completa sus nombres con la libreta de contactos.
- **`conversations`:** guarda los mensajes importados, marcados como tales.
- **`sales`:** no abre ventas para los clientes importados.
- **App:** la oferta al conectar, con el plazo de 24 h.

#### Fuera de alcance
- Importar después de las 24 h.
- Grupos.
- Crear clientes para contactos sin conversación.

#### Sugerencias (tú decides)
- **Medir con un historial grande** antes de cerrar la historia.
- **Por qué:** el despachador revisa cada partición cada 500 ms y avanza un evento por vez, así que la importación podría tardar mucho. Se anotó como caso dudoso en un reporte adversarial de la Fase 0.

---

### 12. Hoy

#### Historia
Como dueño, quiero abrir la app y ver qué tengo que hacer hoy, para no olvidarme de contestar ni de dar seguimiento.

#### Criterios de aceptación
- [ ] Dado un dueño que abre la app, cuando ve Hoy, entonces:
  - encuentra contadores y las listas "Contestar ya", "Dar seguimiento" y "Nuevos";
  - cada pendiente tiene su botón de acción;
  - todo se actualiza sin recargar;
  - si el celular lleva 10 días sin enviar mensajes (#7), ve además el recordatorio de abrir WhatsApp.
- [ ] Dado un mensaje de cliente sin respuesta, cuando pasan X minutos (30 por defecto) dentro del horario de atención, entonces la conversación aparece en "Contestar ya".
- [ ] Dado un mensaje del negocio que el cliente no responde, cuando pasan N horas (24 por defecto), entonces aparece un recordatorio en "Dar seguimiento", que se cierra solo cuando el cliente escribe.
- [ ] Dado el dueño en Más → Ajustes, cuando cambia su horario de atención, X o N, entonces Hoy usa los valores nuevos.

**Sobre los 4 criterios:**
- Evalué partir la historia, pero Ajustes por sí solo no le da nada al dueño, así que se queda dentro.
- Hoy necesita el horario de atención. La api ya permite cambiarlo, pero la app todavía no tiene una pantalla para hacerlo.

#### Plan
- **`reminders`:**
  - Recordatorios de seguimiento: los crea la automatización 5 y se cierran al llegar un mensaje.
  - El recordatorio de abrir WhatsApp (#7).
- **Automatización 4:** una tarea programada al llegar cada mensaje, que respeta el horario del negocio y publica "sin respuesta vencida".
- **Hoy:** la app lo arma con datos de `conversations`, `reminders` y `sales` (§7.2), sin módulo propio en el backend.
- **App** (con `frontend-design`): Hoy y Ajustes, incluido el horario de atención.

#### Fuera de alcance
- "Listos para comprar" (IA, Fase 3).
- Notificaciones push (#13).
- Repartir pendientes desde Hoy (Fase 2).

---

### 13. Notificaciones push

#### Historia
Como dueño, quiero recibir avisos en mi celular aunque tenga la app cerrada, para contestar a tiempo.

#### Criterios de aceptación
- [ ] Dado un dueño que instaló la app y activó las notificaciones, sea durante el alta o desde Ajustes, cuando ocurre algo de esta lista, entonces recibe un aviso:
  - llega un mensaje nuevo;
  - una conversación entra a "Contestar ya";
  - vence un recordatorio, incluido el de abrir WhatsApp.

  Al tocar el aviso, se abre esa conversación o Hoy.
- [ ] Dado un dueño en Ajustes, cuando apaga un tipo de aviso, entonces deja de recibir ese tipo y sigue recibiendo los demás.
- [ ] Dado un dueño con iPhone, cuando abre la app en Safari, entonces la app le explica cómo agregarla a la pantalla de inicio para recibir avisos.

#### Plan
- **Envío:** Web Push en las notificaciones compartidas, junto al correo que ya existe, y se envía desde `workers`.
- **Suscripciones y preferencias** por usuario.
- **Manejadores:** reaccionan a "mensaje recibido", "sin respuesta vencida" y "recordatorio vencido".
- **App** (con `frontend-design`): activación de avisos en el service worker, preferencias en Ajustes y guía para iPhone.

#### Fuera de alcance
- Avisos de asignaciones (Fase 2).
- Avisos de mensajes por correo.

---

### 14. Automatizaciones ya hechas

#### Historia
Como dueño, quiero que la app conteste fuera de horario y me avise de las ventas estancadas, para atender bien sin estar pendiente todo el tiempo.

#### Criterios de aceptación
- [ ] Dado un mensaje que llega fuera del horario de atención, cuando la respuesta fuera de horario está activa, entonces el cliente recibe el texto que el dueño escribió en Ajustes.
- [ ] Dado una venta que lleva X días sin moverse (14 por defecto), cuando el dueño abre Hoy, entonces ve la sugerencia de marcarla como Perdido, y puede aceptarla o descartarla.
- [ ] Dado el dueño en Más → Ajustes → Automatizaciones, cuando abre la lista, entonces ve:
  - cada automatización ya hecha, con su ajuste (minutos, horas, días o texto);
  - la automatización 1, marcada como siempre activa.

#### Plan
- **`automations`:** motor de reglas con:
  - límite de profundidad y de ejecuciones por cliente por hora;
  - registro de cada ejecución;
  - plantilla obligatoria para cualquier mensaje fuera de la ventana de 24 h.
- **Automatización 7:** envía por el mismo camino que un mensaje del dueño (#4).
- **Automatización 6:** una tarea periódica que revisa las ventas abiertas.
- **App** (con `frontend-design`): lista de automatizaciones con sus ajustes, y la sugerencia de Perdido en Hoy.

#### Fuera de alcance
- El editor visual (plan 90, Fase 6).
- La automatización 3, de asignación (Fase 2).

#### Sugerencias (tú decides)
- **Las automatizaciones anteriores:** decidir si la 1, la 2, la 4 y la 5 pasan al motor. Ya existen desde las historias 8, 10 y 12.
  - **A favor:** el diseño dice que todas corren en el mismo motor (§6.7).
  - **En contra:** moverlas no cambia nada que el dueño vea. Conviene hacerlo cuando lo pida el editor visual.

---

### 15. Reportes básicos

#### Historia
Como dueño, quiero ver cómo va mi negocio en los últimos 30 días, para saber si estoy vendiendo más.

#### Criterios de aceptación
- [ ] Dado un dueño en Más → Reportes, cuando abre la pantalla, entonces ve:
  - los prospectos nuevos por semana;
  - las conversaciones sin responder en ese momento;
  - las ventas ganadas del mes, en cantidad y en monto;
  - el origen de los clientes.
- [ ] Dado el dueño en el celular, cuando mira los reportes, entonces cada uno es una tarjeta con la comparación contra la semana anterior. En la PC, se ven como gráficas.
- [ ] Dado un contacto marcado "No es cliente", cuando se calculan los reportes, entonces no cuenta.

#### Plan
- **`reports`:** proyecciones propias, alimentadas por los eventos de clientes, ventas y conversaciones.
- **Definiciones:** las del diseño §6.9. Un prospecto nuevo es un cliente creado en el periodo, y "sin responder" significa lo mismo que en Chats.
- **App** (con `frontend-design`): tarjetas y gráficas.

#### Fuera de alcance
- Reportes completos, por vendedor, y descarga a Excel (plan 30, Fase 4).

---

### 16. Marca NIMBRA en la app

#### Historia
Como dueño, quiero reconocer NIMBRA en mi celular y en la app, para encontrarla rápido entre mis apps y confiar en ella.

#### Criterios de aceptación
- [ ] Dado cualquiera que abre la app, cuando ve la marca en el menú, en el ingreso o en el registro, entonces ve el nombre NIMBRA con su ícono. En el ingreso y el registro ve también el lema "Conecta. Organiza. Crece.".
- [ ] Dado un dueño que instala la app en Android, iPhone o PC, cuando la busca entre sus apps, entonces la encuentra como NIMBRA, con el ícono nuevo, y el ícono no sale recortado en las formas que usa Android.

#### Plan
- **Íconos a partir del logo:**
  - 192 y 512 px;
  - versión adaptable para Android;
  - 1024×1024 para la revisión de Meta.
- **Identidad visual:** se actualiza con `frontend-design`. El logo ya usa el añil (`#26306E`) y el amarillo letrero (`#FFC629`) de la paleta de la Fase 0, así que solo cambian el nombre, el ícono y el lema.
- **Dónde cambia:** el manifest de la PWA, el título de la página y la marca del menú.

#### Fuera de alcance
- La landing (#3), que usa la misma marca.
- El dominio.

#### Antes de construirla
Necesito tu permiso para cambiar tres pruebas existentes que hoy verifican el nombre "Casero":
- `frontend/app/tests/pwa.test.ts`;
- `frontend/app/src/shell/AppShell.test.tsx`;
- el ayudante adversarial `frontend/app/tests/adversarial/fase0-frontend-base/helpers.ts`.

La regla del proyecto es no tocar pruebas existentes sin autorización.

---

### 17. Exportar y eliminar datos (Ley 29733)

#### Historia
Como dueño, quiero descargar los datos de mi negocio y poder borrarlos, o borrar los de un cliente que lo pide, para cumplir la Ley 29733 y tener el control de mi información.

#### Criterios de aceptación
- [ ] Dado el dueño en Más → Ajustes, cuando pide exportar sus datos, entonces descarga un archivo con sus clientes, conversaciones y ventas, que se abre en una hoja de cálculo.
- [ ] Dado un cliente que pide que borren sus datos, cuando el dueño lo elimina desde su ficha y lo confirma, entonces:
  - desaparecen su ficha, sus conversaciones y sus ventas;
  - deja de contar en los reportes;
  - si vuelve a escribir, entra como un cliente nuevo.
- [ ] Dado un dueño que quiere cerrar su cuenta, cuando lo confirma con su contraseña, entonces:
  - se desconecta su WhatsApp de NIMBRA;
  - se borran su negocio, su usuario y todos sus datos;
  - recibe un correo que lo confirma.

#### Plan
- **Borrado:** cada módulo exporta y borra lo suyo cuando recibe "cliente eliminado" u "organización eliminada". Así se cumple R1: ningún módulo toca las tablas de otro.
- **Eliminación del negocio:** dar de baja el número en Meta, borrar sus datos y cerrar sus sesiones.
- **Exportación:** se arma a pedido, en un formato que abra una hoja de cálculo. El formato se elige en la historia 1.
- **Landing:** la página de eliminación de datos (#3) explica este camino, como pide Meta.
- **App** (con `frontend-design`): sección de datos en Ajustes y "Eliminar cliente" en la ficha.

#### Fuera de alcance
- Borrar las copias de respaldo: dependen del hosting.
- Exportar archivos multimedia, porque el plan gratuito no los guarda.

#### Sugerencias (tú decides)
Dos casos dudosos de la Fase 0 se resuelven naturalmente aquí:
- **`memberships.user_id` no tiene llave foránea hacia `users`:** al borrar un usuario quedarían membresías huérfanas. No se agregó porque había que cambiar pruebas de la Tarea 11, así que también necesita tu permiso.
- **No se purgan las sesiones, los intentos de ingreso ni los enlaces de recuperación:** al cerrar una cuenta también deben borrarse.

---

## Preguntas abiertas

Falta esta información. Cada pregunta indica la historia que bloquea.

1. **Historia 3: precios de la landing.** **Resuelta:** ver "Planes y precios".
2. **Historia 3: datos del catálogo.** **Resuelta:** se cargan con una migración; el panel del operador llega en la Fase 2.
3. **Historia 4: plantillas.** **Resuelta:**
   - Los textos están en el Anexo A.
   - El aviso de costo no muestra un monto, porque depende de las tarifas de Meta. Dice: "Este mensaje tiene costo: Meta se lo cobra a tu negocio."
4. **Historia 5: filtro "Míos".** El diseño pone el filtro "Míos" en Chats. En el plan gratuito solo existe el dueño, así que "Míos" sería igual a "Todos". ¿Lo dejamos para la Fase 2?
5. **Historia 6: botón de almacenamiento.**
   - El problema: "Archivo no disponible" ofrece activar el almacenamiento, pero ese plan (30) se compra recién en la Fase 2.
   - La pregunta: ¿qué hace ese botón en la Fase 1?
6. **Historia 6: otros tipos de mensaje.** ¿Cómo se muestran los stickers, las ubicaciones y los contactos compartidos?
7. **Historia 7: aviso de los 14 días.** **Resuelta:** se avisa a los 10 días sin mensajes enviados desde el celular, con un aviso fijo y un recordatorio en Hoy.
8. **Historia 8: etapas.** ¿Una venta puede volver a una etapa anterior, por ejemplo de Negociación a Contactado? ¿Se puede reabrir una venta ganada o perdida?
9. **Historia 9: origen y búsqueda.** ¿Cuáles son las opciones de origen manual? ¿Por qué campos busca el buscador de Clientes: nombre, teléfono, etiqueta?
10. **Historia 12: detalles de Hoy.**
    - ¿"Nuevos" son las ventas en la etapa "Nuevo"?
    - ¿Qué hace el botón de acción de cada pendiente?
    - ¿Los X minutos de "Contestar ya" cuentan solo el tiempo dentro del horario? Por ejemplo: un mensaje que llega 10 minutos antes de cerrar, ¿vence a los 20 minutos de abrir al día siguiente?
11. **Historia 12: recordatorios a mano.** ¿El dueño puede crear recordatorios a mano en la Fase 1, o solo existen los automáticos?
12. **Historia 13: avisos seguidos.** Si un cliente manda 5 mensajes seguidos, ¿el dueño recibe 5 avisos o uno solo?
13. **Historia 14: comportamiento de las automatizaciones.**
    - ¿Cada cuánto se envía la respuesta fuera de horario? ¿Una vez por cliente en cada periodo cerrado, o con cada mensaje?
    - ¿Se pueden apagar las automatizaciones 4 a 7?
    - ¿El registro de ejecuciones se le muestra al dueño?
14. **Historia 15: reportes.**
    - ¿Los clientes importados del historial cuentan como prospectos nuevos? Se crean dentro del periodo, así que inflarían el primer mes.
    - El diseño dice "en PC, gráficas y descarga". ¿Los reportes básicos incluyen descarga, o la descarga es solo la de Excel del plan 30?
15. **Ley 29733.** **Resuelta:** es la historia 17.
16. **Historia 3: detalles de los planes.**
    - **Resuelto:** el plan Gratis puede comprar usuarios adicionales a S/ 10 cada uno, y no hay tope.
    - ¿Los planes llevan nombre? Una idea es tomarlos del lema, porque calzan con lo que agrega cada uno:
      - Organiza (30): reportes y archivos.
      - Conecta (60): más canales y enlaces de origen.
      - Crece (90): IA y editor.
17. **Historia 3: qué agrega cada plan.** **Resuelta:** lo decidió el dueño el 2026-12-03. Faltan el cupo mensual de IA del plan 90 y los GB de almacenamiento del plan 30. La landing los puede mostrar cuando estén definidos.
18. **Historia 16: pruebas.** ¿Me das permiso para cambiar las tres pruebas existentes que verifican "Casero"?

---

## Anexo A: juego fijo de plantillas

### Reglas comunes

- **Categoría *utility*:**
  - Cada plantilla se refiere a algo que el cliente pidió, compró o consultó.
  - Ninguna lleva promociones, descuentos ni ofertas: con eso, Meta la pasaría a *marketing*, que cuesta más.
- **Tono:** de "tú", cálido y corto, en español de Perú. Los montos van en soles: `S/ 45.00`.
- **Datos variables:**

  | Variable | Qué es | Cómo se llena |
  |---|---|---|
  | `{{nombre}}` | El cliente | De su ficha |
  | `{{negocio}}` | El nombre del negocio | Del negocio |
  | `{{detalle}}` | El producto, el pedido o el encargo | De "qué busca" de la venta abierta |
  | `{{monto}}` | El monto | El monto final, o si no hay, el estimado |
  | `{{cuando}}` | Una fecha o un momento | Lo escribe el dueño |

  - El dueño puede corregir cualquier dato antes de enviar.
  - Ningún dato puede ir vacío, porque Meta rechaza el envío.
  - Ningún texto empieza ni termina con un dato variable, porque Meta rechaza esas plantillas.
- **Botones de respuesta rápida:** cuando el cliente toca uno, su respuesta llega como un mensaje y abre de nuevo la ventana de 24 h. Desde ahí, el dueño puede escribir libremente.
- **En Meta:**
  - Cada plantilla se llama `nimbra_<situación>`, está en español y es igual para todos los negocios.
  - Se registra en la cuenta de cada negocio al conectar, y la app oculta las que Meta no aprobó (#4).

### Retomar la conversación

| Plantilla | Cuándo se usa | Texto | Botones |
|---|---|---|---|
| `nimbra_respuesta_tardia` | El cliente escribió y nadie le contestó antes de que se cerrara la ventana | Hola {{nombre}}, disculpa la demora en responder tu mensaje. En {{negocio}} ya podemos ayudarte con tu consulta. ¿Seguimos por aquí? | Sí, sigamos · Ya no es necesario |
| `nimbra_seguimiento_consulta` | "Dar seguimiento" con la ventana cerrada, cuando se sabe qué busca el cliente | Hola {{nombre}}, te escribimos de {{negocio}} por tu consulta sobre {{detalle}}. ¿Pudiste revisar lo que te enviamos? | Sí, me interesa · Tengo una duda · Ya no, gracias |
| `nimbra_retomar_conversacion` | Igual que la anterior, cuando no se sabe qué busca | Hola {{nombre}}, quedó pendiente nuestra conversación en {{negocio}}. Cuando puedas, respóndenos por aquí y seguimos. | Sigamos · Ya no, gracias |

### Precio y disponibilidad

| Plantilla | Cuándo se usa | Texto | Botones |
|---|---|---|---|
| `nimbra_precio_consultado` | El dueño ya tiene el precio que el cliente le pidió | Hola {{nombre}}, ya tenemos el precio de {{detalle}} que nos consultaste: S/ {{monto}}. ¿Te lo separamos? | Sí, sepáramelo · Tengo una duda · Ya no, gracias |
| `nimbra_ya_disponible` | Llegó lo que el cliente pidió y no había | Hola {{nombre}}, ya llegó lo que nos pediste en {{negocio}}: {{detalle}}. ¿Te lo separamos? | Sí, sepáramelo · Ya no, gracias |

### Pedidos y encargos

| Plantilla | Cuándo se usa | Texto | Botones |
|---|---|---|---|
| `nimbra_pedido_confirmado` | El cliente hizo un pedido o dejó un encargo | Hola {{nombre}}, en {{negocio}} confirmamos tu pedido: {{detalle}}. Te avisaremos por aquí cuando esté listo. | — |
| `nimbra_pedido_listo` | El pedido o el encargo (una prenda, un calzado) está listo | Hola {{nombre}}, tu pedido ya está listo: {{detalle}}. Puedes recogerlo en {{negocio}} en nuestro horario de atención. | Paso hoy · Paso mañana · Otro día |
| `nimbra_recordatorio_recojo` | El pedido listo lleva días sin que lo recojan | Hola {{nombre}}, te recordamos que tu pedido de {{detalle}} te espera en {{negocio}}. ¿Cuándo pasas a recogerlo? | Hoy · Mañana · Otro día |
| `nimbra_pedido_direccion` | Falta la dirección para enviar el pedido | Hola {{nombre}}, para enviarte tu pedido de {{detalle}} necesitamos tu dirección. ¿Nos la mandas por aquí? | Prefiero recogerlo |
| `nimbra_pedido_en_camino` | El pedido salió a entrega | Hola {{nombre}}, tu pedido de {{detalle}} ya salió de {{negocio}} y llega {{cuando}}. Si tienes alguna duda, respóndenos por aquí. | — |
| `nimbra_pedido_retraso` | El pedido se va a demorar | Hola {{nombre}}, tu pedido de {{detalle}} se va a demorar un poco más. La nueva fecha es {{cuando}}. Disculpa las molestias. | Está bien · Tengo una duda |
| `nimbra_pedido_cancelado` | El pedido se canceló | Hola {{nombre}}, te confirmamos que tu pedido de {{detalle}} quedó cancelado. Si fue un error o quieres pedir otra cosa, respóndenos por aquí. | — |

### Pagos

| Plantilla | Cuándo se usa | Texto | Botones |
|---|---|---|---|
| `nimbra_saldo_pendiente` | Falta pagar un saldo, por ejemplo después de un adelanto | Hola {{nombre}}, te recordamos que queda un saldo de S/ {{monto}} por tu pedido de {{detalle}}. Puedes pagarlo al recoger o escribirnos por aquí para coordinar. | Ya pagué · Quiero coordinar |
| `nimbra_pago_recibido` | Llegó el pago del cliente | Hola {{nombre}}, recibimos tu pago de S/ {{monto}} por {{detalle}}. ¡Gracias por tu compra en {{negocio}}! Cualquier consulta, respóndenos por aquí. | — |

### Visitas

| Plantilla | Cuándo se usa | Texto | Botones |
|---|---|---|---|
| `nimbra_recordatorio_visita` | El cliente tiene una visita: la prueba de una prenda, la toma de medidas o una cita | Hola {{nombre}}, te recordamos tu visita a {{negocio}} el {{cuando}} para {{detalle}}. ¿Nos confirmas? | Confirmo · Necesito cambiarla |

### Riesgos por verificar con Meta antes de registrarlas

- **Categoría:** las más expuestas a que Meta las clasifique como *marketing*, o a que las rechace, son:
  - `nimbra_seguimiento_consulta`;
  - `nimbra_retomar_conversacion`;
  - `nimbra_precio_consultado`;
  - `nimbra_ya_disponible`.

  Aunque Meta las reclasifique, la app las sigue mostrando con el mismo aviso de costo.
- **Proporción de datos variables:** Meta rechaza plantillas con muchos datos variables para lo corto del texto. `nimbra_recordatorio_visita` es la más cargada: tiene 4.
- **Límite de ediciones** de una plantilla ya aprobada. No lo confirmé en la documentación vigente.
