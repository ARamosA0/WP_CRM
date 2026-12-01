# Plan maestro de desarrollo: CRM de WhatsApp para negocios de barrio (Perú)

**Diseño:** `docs/superpowers/specs/2026-11-30-wa-crm-design.md`. Este plan maestro ordena el trabajo. Cada fase tiene su propio plan detallado, escrito con el skill `writing-plans`.

| Plan | Estado |
|---|---|
| `2026-11-30-fase-0-cimientos.md` | Escrito |
| Fase 1 (núcleo gratuito) | Se escribe al cerrar el Hito B de la Fase 0 |
| Fases 2 a 7 | Se escribe cada una cuando la anterior entra en QA |

---

## 1. Módulos del sistema

Todos viven en `backend/internal/modules/<módulo>/` con las capas `domain/`, `application/`, `infrastructure/` y `delivery/`. Ningún módulo importa a otro (reglas R1–R7, diseño §7.2).

| Módulo | Qué hace | Publica | Consume | Fase |
|---|---|---|---|---|
| `auth` | Registro, ingreso, sesiones, cierre de sesión, recuperación de contraseña, middleware de sesión y de origen | — | — | 0 |
| `users` | Usuarios (correo normalizado, nombre, contraseña con hash) | — | — | 0 |
| `organizations` | Negocio (giro, zona horaria, horario de atención, ajustes), membresías y roles. Ficha del negocio en la Fase 3 | `organizacion.creada` | — | 0 |
| `channels` | Interfaz común de canales, WhatsApp Cloud API, Embedded Signup v4, coexistencia, historial, plantillas fijas, estado de conexión | `mensaje.recibido`, `mensaje.estado_actualizado`, `mensaje.eco_celular`, `canal.conectado`, `canal.desconectado` | `webhook.meta_recibido` (del receptor), `mensaje.enviar_solicitado` | 1 |
| `conversations` | Bandeja, mensajes, ventana de 24 h, sin responder, marcar como atendido, archivos bajo demanda. Mantiene una **proyección local** del cliente, su venta y su vendedor para pintar la lista sin leer otros módulos | `mensaje.enviar_solicitado`, `conversacion.sin_respuesta_vencida` | `mensaje.*`, `cliente.creado`, `cliente.actualizado`, `venta.*` | 1 |
| `leads` | Clientes (personas), identidades por canal, etiquetas, origen, "No es cliente", importación del historial | `cliente.creado`, `cliente.actualizado` | `mensaje.recibido`, `mensaje.eco_celular` | 1 |
| `sales` | Ventas, etapas, embudo, cliente que regresa, pausa de 48 h, descartar, Perdido. Asignación en la Fase 2 | `venta.creada`, `venta.etapa_cambiada`, `venta.ganada`, `venta.perdida`, `venta.descartada`, `venta.asignada` | — (lo invocan `automations` por puerto y el usuario por HTTP) | 1 |
| `reminders` | Recordatorios y seguimientos de "Dar seguimiento" | `recordatorio.vencido` | `mensaje.*` (para cerrar seguimientos) | 1 |
| `automations` | Motor de reglas, automatizaciones ya hechas (1, 2, 4, 5, 6, 7) y registro de ejecuciones. Editor visual en la Fase 6 | según la acción | `mensaje.recibido`, `cliente.creado`, `venta.*`, `conversacion.sin_respuesta_vencida` | 1 |
| `reports` | Proyecciones propias por evento. Básicos en la Fase 1, completos en la Fase 4 | — | casi todos | 1 |
| `billing` | Catálogo (lectura pública para la landing en la Fase 1). Compras, suscripciones, permisos y Mercado Pago Perú en la Fase 2 | `pago.aprobado`, `pago.fallido`, `permiso.otorgado`, `permiso.por_vencer`, `permiso.vencido` | `webhook.mercadopago_recibido` | 1–2 |
| `media` | Almacenamiento de archivos tipo S3 (upgrade) | — | `mensaje.recibido`, `mensaje.enviado`, `permiso.*` | 2 |
| `admin` | Panel del operador: negocios, catálogo, permisos manuales, métricas | — | — | 2 |
| `ai` | Leer al cliente, resúmenes, resumen del día, sugerencias, cupos | `ia.lectura_completada` | `mensaje.recibido` (con espera), `permiso.*` | 3 |
| `links` | Enlaces de origen para reels, TikToks y shorts: clic → redirección a WhatsApp con código | `enlace.clic` | `mensaje.recibido` (para detectar el código) | 5 |
| `appointments` | Agenda de citas (peluquerías, clínicas, clases), primer módulo por giro (tentativo) | `cita.*` | `mensaje.recibido` | 7 |

**Fuera de `modules/`:**

- **`internal/platform/`:** `config`, `database` (pool, transacciones con RLS, migraciones), `httpserver` (servidor, respuestas, errores), `eventbus` (outbox y despachador en Postgres; RabbitMQ después), `jobs` (tareas programadas y periódicas), `crypto`, `logging`.
- **`internal/shared/`:** `apperr` (errores de dominio), `events` (contrato de eventos), `jobs` (contrato para programar tareas), `tx` (contrato de transacción), `authctx` (principal autenticado) y `notifications` (correo y Web Push).
- **`internal/workers/`:** ciclos del despachador y del planificador, y registro de los manejadores de cada módulo.
- **`cmd/`:** `api`, `receptor`, `workers` y `migrate`. Son la raíz de composición: aquí se conectan los puertos entre módulos.
- **Frontend:** `frontend/app` (PWA) desde la Fase 0 y `frontend/landing` (HTML estático) desde la Fase 1.

## 2. Fases, hitos y ramas

Cada **hito** es una rama `feature/*` creada desde `dev` en su propio worktree (`.worktrees/<nombre>`). Cada hito termina con el pipeline en verde, las pruebas adversariales y un PR hacia `dev`.

| Fase | Hitos (ramas) | Criterio de salida |
|---|---|---|
| **0. Cimientos** | `feature/fase0-backend-base`, `feature/fase0-cuentas`, `feature/fase0-frontend-base`, `feature/fase0-entrega` | Un negocio se registra, entra y ve la app vacía en celular, tablet y PC. `make ci` y GitHub Actions en verde. |
| **1. Núcleo gratuito** | `feature/fase1-canal-whatsapp`, `feature/fase1-conversaciones`, `feature/fase1-clientes-ventas`, `feature/fase1-hoy-recordatorios`, `feature/fase1-automatizaciones`, `feature/fase1-reportes-basicos`, `feature/fase1-landing` | Beta cerrada en Perú: un negocio real conecta su WhatsApp con coexistencia, recibe y contesta, y trabaja su embudo y Hoy. Landing publicada con precios y páginas legales. |
| **2. Cobros y vendedores** | `billing`, `admin`, vendedores y asignación, `media` | Cobro real con Mercado Pago Perú (pago único y suscripción). |
| **3. IA** | `ai` + ficha del negocio | Upgrade de IA a la venta, con el modelo elegido. |
| **4. Reportes completos** | `reports` completos | Upgrade de reportes a la venta. |
| **5. Canales y fuentes** | Instagram, Messenger, `links` | Upgrades de canales y enlaces de origen a la venta. |
| **6. Editor visual** | `automations` (constructor) | Upgrade del editor a la venta. |
| **7. Citas (tentativa)** | `appointments`, con su propio diseño | Primer módulo por giro. |

## 3. Flujo obligatorio por hito

1. **Crear el worktree** desde `dev` con el skill `using-git-worktrees`: `.worktrees/<nombre>` en la rama `feature/<nombre>`.
2. **TDD por tarea** (skill `test-driven-development`): prueba que falla → código mínimo → prueba que pasa → commit.
3. **No modificar ni borrar pruebas existentes** sin preguntar al dueño del producto. Si una parece incorrecta, se detiene el trabajo y se pregunta.
4. **Interfaces** con el skill `frontend-design`.
5. **`make ci` en verde** localmente.
6. **Pruebas adversariales:** se lanza otro agente con el protocolo de `docs/process/adversarial-testing.md`. Si encuentra fallas, se corrige el código con TDD (la prueba adversarial roja es la prueba que falla) y se vuelve a correr `make ci`.
7. **Push y PR** `feature/*` → `dev`, con el reporte adversarial y el resultado de `make ci` en la descripción. GitHub Actions vuelve a correr el pipeline.
8. **QA manual** de la fase en staging (celular, tablet y PC) antes del PR de liberación `dev` → `main`.

## 4. Trabajo en paralelo (fuera del código)

| Tarea | Cuándo | Responsable |
|---|---|---|
| Publicar la política de privacidad (página provisional) | Antes de iniciar el trámite con Meta | Dueño del producto (redacción); Claude puede generar la página |
| Verificación del negocio en Meta + revisión de la app + verificación de acceso (Tech Provider) | Desde el día 1 | Dueño del producto |
| Confirmar la coexistencia en Perú en la lista oficial de Meta | Antes de la beta | Dueño del producto |
| Verificar Mercado Pago Perú en sandbox: cobro en PEN, suscripciones, Yape | Antes del plan de la Fase 2 | Dueño del producto o Claude con credenciales de sandbox |
| Elegir hosting para staging | Al final de la Fase 0 | Dueño del producto |
| Definir la emisión de comprobantes SUNAT de la plataforma | Antes de cobrar (Fase 2) | Dueño del producto |
| Elegir el modelo de IA midiendo calidad y costo | Antes del plan de la Fase 3 | Dueño del producto, con un comparativo preparado por Claude |
