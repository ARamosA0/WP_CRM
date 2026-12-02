---
status: living
updated_at: "2026-12-01"
---

# Roadmap — WP_CRM (CRM de WhatsApp para negocios de barrio)

> **Una descomposición, no una promesa.** La idea general dividida en pasos incrementales: qué es cada paso, de dónde sale, qué tan grande es y en qué orden y carriles paralelos los recorremos. **Sin fechas** (salvo el historial de lo entregado) y **sin puntajes**: el orden es la priorización. La *solución* de cada paso vive en su spec, en `docs/features/<slug>/`, no aquí.
>
> **Fuente:** «diseño» en la columna Source es [`docs/superpowers/specs/2026-11-30-wa-crm-design.md`](superpowers/specs/2026-11-30-wa-crm-design.md). La lista de módulos y eventos sigue en el [plan maestro](superpowers/plans/2026-11-30-plan-maestro.md) §1.

## Destination

Un negocio de barrio en Perú conecta su WhatsApp Business sin dejar de usar el celular, cada persona que le escribe queda como cliente con sus ventas avanzando en un embudo, el dueño abre la app y sabe qué hacer hoy, y paga con Mercado Pago por vendedores y funciones extra (IA, reportes completos, canales, enlaces de origen, editor visual y almacenamiento).

## Steps

| # | Step | Source | Size | Status |
|---|---|---|:---:|---|
| 1 | Bus de eventos y tareas programadas: los módulos se comunican por eventos en PostgreSQL y existe el proceso `workers`. Es el resto del Hito A. Las tareas 1–6 ya están hechas en la rama `feature/fase0-backend-base` | diseño §7.3 · §9 | M | idea |
| 2 | Cuentas: un negocio se registra (giro, zona horaria y horario), entra, cierra sesión y recupera su contraseña. Incluye el contrato OpenAPI | diseño §6.2 · §9 | L | idea |
| 3 | App base: PWA instalable con identidad visual, barra inferior o menú lateral, registro e ingreso, y la app vacía en celular, tablet y PC | diseño §6.6 · §9 | L | idea |
| 4 | Entrega: contenedores, proceso `receptor`, compose completo y GitHub Actions en verde | diseño §7.8 · §8.3 | M | idea |
| 5 | Landing con planes y precios leídos del catálogo, preguntas frecuentes y páginas legales (privacidad, términos y eliminación de datos) | diseño §6.13 | M | idea |
| 6 | Conectar WhatsApp con coexistencia: Embedded Signup v4, webhooks firmados, plantillas fijas, estado de la conexión y aviso de desconexión | diseño §6.2 | XL | idea |
| 7 | Chats: quien escribe queda como cliente. El negocio recibe y contesta dentro de la ventana de 24 h, ve los estados de entrega, los ecos del celular y "Marcar como atendido" | diseño §6.4 | L | idea |
| 8 | Clientes y ventas: embudo con etapas fijas, cliente que regresa, pausa de 48 h, descartar o perder, "No es cliente", etiquetas y origen manual | diseño §6.3 | L | idea |
| 9 | Importación del historial de 6 meses al conectar: clientes con conversación, sin venta abierta y fuera de "Sin responder" | diseño §6.2 | M | idea |
| 10 | Hoy, recordatorios y Web Push: "Contestar ya" (automatización 4), "Dar seguimiento" (automatización 5) y "Nuevos" | diseño §6.6 · §6.7 · §6.12 | L | idea |
| 11 | Automatizaciones ya hechas: el motor de reglas con su registro de ejecuciones y las automatizaciones 2 (cliente que regresa), 6 (venta estancada) y 7 (fuera de horario) | diseño §6.7 | L | idea |
| 12 | Reportes básicos de los últimos 30 días: prospectos, sin responder, ventas ganadas y origen | diseño §6.9 | M | idea |
| 13 | Cobros y panel de administración: permisos con vencimiento, pago único y suscripción con Mercado Pago, avisos de vencimiento, y panel del operador con catálogo, negocios, conciliación y permisos manuales | diseño §6.1 · §6.11 | XL | idea |
| 14 | Vendedores y asignación: invitar vendedores (de pago), asignar a mano o automáticamente (automatización 3), disponibilidad, visibilidad y atribución de ecos | diseño §6.5 | L | idea |
| 15 | Almacenamiento de archivos (upgrade): copia a almacenamiento tipo S3 con cupo en GB | diseño §6.4 | M | idea |
| 16 | IA (upgrade): ficha del negocio, leer al cliente, resúmenes, resumen del día, respuestas sugeridas y "Listos para comprar" | diseño §6.8 | L | idea |
| 17 | Reportes completos (upgrade): por vendedor, tiempos de respuesta, conversión, origen detallado y descarga a Excel | diseño §6.9 | L | idea |
| 18 | Instagram y Messenger (upgrade) en la misma bandeja | diseño §6.10 | L | idea |
| 19 | Enlaces de origen para reels, TikToks y shorts: clic → WhatsApp con código → origen automático | diseño §6.10 | M | idea |
| 20 | Editor visual de automatizaciones (upgrade) sobre el mismo motor | diseño §6.7 | L | idea |

## Not yet specified

Nada por ahora. Todos los pasos están formulados en el diseño. Citas se pasó a *Out of scope* por decisión del dueño del producto.

| Area | What we'd have to learn | Blocks | How it gets sharpened |
|---|---|:---:|---|
| — | — | — | — |

## Out of scope

- **Citas** (`appointments`, la Fase 7 tentativa): el dueño del producto la sacó de este roadmap. Tendrá su propio diseño y, si vuelve, entra como un cambio de alcance explícito.
- **Facturación electrónica SUNAT dentro del producto:** los comprobantes se emiten fuera del sistema (diseño §3).
- **Formularios de anuncios** (Facebook Lead Ads y Google Ads) (diseño §3).
- **Campañas masivas o difusiones** (diseño §3).
- **Inventario, punto de venta y catálogo con existencias** (diseño §3).
- **App nativa en tiendas:** la app es una PWA (diseño §3).
- **Llamadas de voz o video y grupos de WhatsApp** (diseño §3).
- **Números de WhatsApp solo en la API, sin app en el celular:** solo coexistencia (diseño §3).
- **RabbitMQ en esta etapa:** los eventos van por PostgreSQL (diseño §7.3).

## Open decisions

| # | Question | Type | Owner | Blocks |
|---|---|:---:|:---:|:---:|
| D1 | ¿Qué modelo de IA se usa (Opus, Sonnet o Haiku 5.5), medido en calidad y costo sobre conversaciones reales? | prototype | human | 16 |
| D2 | Precios en soles por vendedor y por upgrade, duraciones del pago único, cupo de IA gratuito, GB de almacenamiento y días de gracia | grilling | human | 13 |
| D3 | ¿Cómo se emiten los comprobantes SUNAT de la plataforma: con un proveedor externo o a mano? | grilling | human | 13 |
| D4 | ¿Meta exige un método de pago a los negocios dados de alta por un Tech Provider, incluso en el plan gratuito? | research | agent | 6 |
| D5 | ¿Perú figura en la lista oficial de Meta de países con coexistencia? | research | agent | 6 |
| D6 | ¿Qué hosting se usa para staging? | grilling | human | 4 |
| D7 | Mercado Pago Perú en sandbox: cobro en PEN, suscripciones, Yape, y si PagoEfectivo funciona con Checkout Pro | prototype | human | 13 |
| D8 | Completar el trámite de Tech Provider con Meta (requiere la política de privacidad publicada) | task | human | 6 |

## Decisions so far

- Monolito modular con eventos, desplegado como `api`, `receptor` y `workers` → [diseño §5](superpowers/specs/2026-11-30-wa-crm-design.md)
- Eventos por PostgreSQL detrás de una interfaz; RabbitMQ después → [diseño §7.3](superpowers/specs/2026-11-30-wa-crm-design.md)
- Estructura del backend, capas por módulo y reglas R1–R8 → [diseño §7.2](superpowers/specs/2026-11-30-wa-crm-design.md) · [architecture-map](architecture-map.md)
- Perú, PEN, `America/Lima` y español peruano → [diseño §2](superpowers/specs/2026-11-30-wa-crm-design.md)
- Solo coexistencia con WhatsApp Business → [diseño §3](superpowers/specs/2026-11-30-wa-crm-design.md)
- Trabajo con SDD, una feature por paso, y el plan de la Fase 0 archivado → [plan maestro](superpowers/plans/2026-11-30-plan-maestro.md) · [flujo de trabajo](process/flujo-de-trabajo.md)
- Hoy va antes que el motor de automatizaciones e incluye las automatizaciones 4 y 5; el panel de administración se une a Cobros; la landing se adelanta a la oleada 2; Citas queda fuera de alcance → decisión del dueño del producto en `/sdd:roadmap` (ver *Steps* y *Out of scope*)

## Dependency graph

```mermaid
flowchart LR
  s1["1 · Bus de eventos"] -->|organizacion.creada viaja por el bus| s2["2 · Cuentas"]
  s1 -->|el receptor publica los webhooks al bus| s4["4 · Entrega"]
  s2 -->|las pantallas de sesión consumen la API de auth| s3["3 · App base"]
  s2 -->|la conexión pertenece a un negocio con sesión| s6["6 · Conectar WhatsApp"]
  s4 -->|los webhooks de Meta llegan al receptor| s6
  s6 -->|los mensajes llegan como mensaje.recibido| s7["7 · Chats"]
  s3 -->|Chats vive dentro del shell de la app| s7
  s7 -->|la venta se abre sobre el cliente que crea leads| s8["8 · Clientes y ventas"]
  s7 -->|los importados entran como clientes y chats| s9["9 · Historial"]
  s8 -->|Hoy lista ventas nuevas y seguimientos| s10["10 · Hoy y push"]
  s8 -->|las automatizaciones 2 y 6 actúan sobre ventas| s11["11 · Automatizaciones"]
  s10 -->|la sugerencia de Perdido se muestra en Hoy| s11
  s8 -->|reporta ventas ganadas y origen| s12["12 · Reportes básicos"]
  s2 -->|los permisos son por negocio| s13["13 · Cobros y admin"]
  s5["5 · Landing"] -->|el catálogo nace con la landing| s13
  s13 -->|los vendedores se cobran| s14["14 · Vendedores"]
  s11 -->|la automatización 3 corre en el motor| s14
  s13 -->|requiere el permiso de almacenamiento| s15["15 · Archivos"]
  s7 -->|son los adjuntos de los mensajes| s15
  s13 -->|el cupo de IA es un permiso| s16["16 · IA"]
  s10 -->|Listos para comprar vive en Hoy| s16
  s12 -->|amplía los reportes básicos| s17["17 · Reportes completos"]
  s14 -->|reportes por vendedor| s17
  s6 -->|interfaz común de canales| s18["18 · Instagram y Messenger"]
  s13 -->|son un upgrade de pago| s18
  s8 -->|llena el origen de la venta| s19["19 · Enlaces de origen"]
  s13 -->|son un upgrade de pago| s19
  s11 -->|usa el mismo motor| s20["20 · Editor visual"]
  s13 -->|es un upgrade de pago| s20
```

## Execution path

Las zonas salen de `docs/architecture-map.md`. `backend/internal/modules/` y `frontend/` todavía no existen. `backend/cmd/api` es la raíz de composición que comparten varios pasos: allí solo se agregan registros, así que un conflicto ahí es trivial y no bloquea el paralelismo. `(new)` se marca en la primera aparición de cada zona; las menciones posteriores se refieren a esa misma zona, creada en una oleada anterior.

| Wave | Steps | Zone per step (why parallel-safe) | Unlocks |
|:---:|---|---|---|
| 1 | 1 | 1: `backend/internal/platform` + `backend/cmd/workers` (new) | 2, 4 |
| 2 | 2 ∥ 4 ∥ 5 | 2: `backend/internal/modules/{auth,users,organizations}` (new) + `backend/api` (new) · 4: `deploy` + `.github/workflows` (new) + `backend/cmd/receptor` (new) · 5: `frontend/landing` (new) + `backend/internal/modules/billing` (new) | 3, 6, 13 |
| 3 | 3 ∥ 6 | 3: `frontend/app` (new) · 6: `backend/internal/modules/channels` (new) | 7, 18 |
| 4 | 7 | 7: `backend/internal/modules/{conversations,leads}` (new) + Chats en `frontend/app` | 8, 9, 15 |
| 5 | 8 | 8: `backend/internal/modules/sales` (new) + Clientes en `frontend/app` | 10, 11, 12, 19 |
| 6 | 9 ∥ 10 ∥ 12 | 9: historial en `modules/channels` + importación en `modules/leads` · 10: `backend/internal/modules/reminders` (new) + Hoy en `frontend/app` · 12: `backend/internal/modules/reports` (new) + Reportes en `frontend/app` | 11, 16, 17 |
| 7 | 11 ∥ 13 | 11: `backend/internal/modules/automations` (new) · 13: `modules/billing` + `backend/internal/modules/admin` (new) + Plan y pagos en `frontend/app` | 14, 15, 16, 18, 19, 20 |
| 8 | 14 ∥ 15 | 14: membresías en `modules/organizations` + Vendedores en `frontend/app` · 15: `backend/internal/modules/media` (new) | 17 |
| 9 | 16 ∥ 17 | 16: `backend/internal/modules/ai` (new) · 17: `modules/reports` | — |
| 10 | 18 ∥ 19 ∥ 20 | 18: adaptadores nuevos en `modules/channels` · 19: `backend/internal/modules/links` (new) · 20: constructor en `modules/automations` + editor en `frontend/app` | — |

## Shipped

| Step | Shipped | Link |
|---|---|---|
| — | — | — |
