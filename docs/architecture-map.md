---
status: current
mode: current            # current (brownfield scan) | greenfield-bootstrap (target foundation)
updated_at: "2026-12-01"
reflects_commit: "6bda3f9"
# machine-readable keys — filled by survey from the explorer's findings; "" = unknown, NEVER guessed.
# implement's command-detection cascade reads test_cmd/lint_cmd right after the settings override.
language: "go 1.27"
build_cmd: ""
test_cmd: "make test-unit"
lint_cmd: "make lint"
migration_tool: "goose v3 (embedded, Provider API)"
frontend: ""
---

# Architecture map — WP_CRM (CRM de WhatsApp para negocios de barrio)

> Arquitectura **actual**: lo que existe hoy en el código. La genera `survey` y la leen specify, design, data-model e implement. Se refresca con `survey` cuando el repo se aleja de `reflects_commit`.
>
> La visión de destino está en `docs/superpowers/specs/2026-11-30-wa-crm-design.md` y se reconcilia al final. Este mapa describe solo lo construido.

## Stack

- Lenguaje / runtime: Go 1.27 (`backend/go.mod:3`). Módulo `github.com/ARamosA0/WP_CRM/backend`.
- Dependencias directas:
  - `github.com/jackc/pgx/v5` v5.13.0
  - `github.com/pressly/goose/v3` v3.30.2
  - `github.com/google/uuid` v1.6.0
  - `github.com/testcontainers/testcontainers-go` v0.45.0 (solo en pruebas)
- HTTP con `net/http` estándar (ServeMux con patrones `"MÉTODO /ruta"`), en `backend/internal/platform/httpserver/server.go:21`.
- Logging con `log/slog` y handler JSON a stdout (`backend/cmd/api/main.go:28`).
- Build, pruebas y lint (`Makefile`):
  - `make ci`: encadena `fmt-check`, `vet`, `lint`, `arch`, `test-unit` y `test-integration`.
  - `make lint`: golangci-lint v2.15.0 vía `go run`, configurado en `backend/.golangci.yml` (govet, staticcheck, errcheck, ineffassign, unused, gosec y revive).
  - `make arch`: `go test -count=1 ./tests/architecture/...`.
  - `make test-unit`: `go test -short ./...`.
  - `make test-integration`: `go test -count=1 ./...`; requiere Docker.
  - `make migrate`: `go run ./cmd/migrate`.

## C4 — system as it is

```mermaid
C4Container
    title Contenedores actuales — WP_CRM
    Person(dev, "Desarrollador u operador", "Corre los binarios y las migraciones")
    Container(api, "cmd/api", "Go net/http", "Solo responde GET /healthz; aún no conecta a la base")
    Container(migrate, "cmd/migrate", "Go + goose", "Aplica las migraciones embebidas con el rol dueño")
    ContainerDb(pg, "PostgreSQL 18", "postgres:18-alpine", "Esquema base: rol app_user y funciones de RLS")
    Container(mail, "Mailpit", "axllent/mailpit v1.34.1", "SMTP de pruebas local")
    Rel(dev, api, "HTTP")
    Rel(dev, migrate, "CLI")
    Rel(migrate, pg, "goose, rol dueño")
```

## Module inventory

| Module | Path | Layers | Wired at | Responsibility |
|---|---|---|---|---|
| platform/config | `backend/internal/platform/config` | infraestructura compartida | (aún no se usa en `cmd/api`) | Carga y validación de variables de entorno (`config.go:54`) |
| platform/database | `backend/internal/platform/database` | infraestructura compartida | `backend/cmd/migrate/main.go` | Pool pgx (`postgres.go:13`), migraciones (`migrate.go:22`), transacciones con RLS (`tx.go:69`) |
| platform/httpserver | `backend/internal/platform/httpserver` | infraestructura compartida | `backend/cmd/api/main.go:35` | Servidor, `/healthz`, `WriteJSON`, `WriteError` y `DecodeJSON` |
| shared/apperr | `backend/internal/shared/apperr` | contrato compartido | — | Errores de dominio tipados (`apperr.go:61`) |
| shared/tx | `backend/internal/shared/tx` | contrato compartido | — | Interfaz `tx.Runner` (`tx.go:26`) |
| tests/architecture | `backend/tests/architecture` | pruebas | `make arch` | Reglas de dependencia R1–R8 (`rules.go:222`) |
| tests/testkit | `backend/tests/testkit` | pruebas | — | Postgres en contenedor con una base por prueba (`postgres.go:79`) |
| migrations | `backend/migrations` | SQL embebido | `backend/internal/platform/database/migrate.go:22` | `00001_base.sql` y `00002_revoke_rls_helper.sql` |
| *(módulos de negocio)* | `backend/internal/modules/` | — | — | **No existen aún** |
| *(workers)* | `backend/internal/workers/` | — | — | **No existe aún** |

## Conventions (cited — the rules a new feature must match)

- **Capas y dependencias:**
  - Cada módulo vive en `internal/modules/<m>/{domain,application,infrastructure,delivery}`.
  - Las reglas R1–R8 se verifican en `backend/tests/architecture/rules.go:118` (`rule`) y `:222` (`Check`), con `make arch`.
  - Un módulo nunca importa otro (R1).
  - `domain` solo importa `shared` y no usa librerías de infraestructura como `pgx`, `net/http` o `database/sql` (R2).
  - `application` solo importa su propio `domain` y `shared` (R3).
  - Solo `cmd/`, `internal/workers/` y `tests/` conectan módulos (R7).
  - `testcontainers` solo se usa en `tests/` (R8).
- **Wiring:** la raíz de composición es `cmd/`. Las rutas se registran con `(*httpserver.Server).Handle` (`backend/internal/platform/httpserver/server.go:29`).
- **Error handling:**
  - Los errores son `apperr.Error{Kind, Code, Message, Err}` (`backend/internal/shared/apperr/apperr.go:61`). Los constructores siguen el patrón de `apperr.Invalid(code, msg)` (`:93`).
  - `Code` tiene la forma `<modulo>.<motivo>` y `Message` está en español.
  - `KindInternal` es el valor cero, así que un error sin Kind falla cerrado.
  - En HTTP, `httpserver.WriteError` (`backend/internal/platform/httpserver/respond.go:43`) responde `{"error":{"code","message"}}`. Los errores internos se registran en el log y el cliente recibe un 500 genérico.
  - `DecodeJSON` (`respond.go:70`) acepta como máximo 1 MiB y rechaza campos desconocidos. Nunca se leen del JSON del cliente campos sensibles como role, organization_id o user_id.
- **IDs:** `github.com/google/uuid`. `uuid.Nil` significa "sin negocio" y `InOrgTx` lo rechaza (`backend/internal/platform/database/tx.go:19`).
- **Persistence / DB access:**
  - Se usa `database.TxManager` (`tx.go:69`). `Q(ctx)` (`tx.go:78`) devuelve la transacción del contexto o, si no hay, el pool.
  - `InTx` (`tx.go:86`) abre una transacción sin negocio. `InOrgTx` fija `app.organization_id` solo dentro de la transacción.
  - Las llamadas anidadas se unen a la transacción exterior. No hay savepoints (documentado en `backend/internal/shared/tx/tx.go:26`).
  - Un contexto reutilizado después de cerrar la transacción falla con `pgx.ErrTxClosed`.
- **Multiempresa (RLS):**
  - Toda tabla de negocio lleva `organization_id uuid not null` y se protege con `SELECT app_enable_tenant_rls('<tabla>')` (`backend/migrations/00001_base.sql:23`), que aplica ENABLE y FORCE RLS y la política `tenant_isolation`.
  - La app se conecta como `app_login`, miembro de `app_user`, sin superusuario ni BYPASSRLS.
  - Solo el dueño del esquema puede ejecutar el helper de RLS (`00002_revoke_rls_helper.sql`).
- **Migrations:**
  - Se usa goose con `embed`, y los archivos se nombran `NNNNN_descripcion.sql`, con la siguiente libre `00003`.
  - Cada archivo tiene `-- +goose Up` y `-- +goose Down`. Los bloques `$$` van entre `StatementBegin` y `StatementEnd` (`backend/migrations/00001_base.sql:8-9`).
  - Se aplican con `database.Migrate` (`migrate.go:22`), que usa un lock de sesión.
- **Tests:**
  - Las pruebas viven en paquetes externos (`<pkg>_test`).
  - Las de integración hacen `t.Skip` bajo `-short` (`backend/internal/platform/database/migrate_test.go:13`) y usan `testkit.NewPostgres(t)` (`backend/tests/testkit/postgres.go:79`). Cada prueba recibe una base nueva con dos pools: `Owner`, que es superusuario y se usa solo para preparar datos, y `App`, que es el rol real de la app.
  - Las pruebas adicionales van en archivos nuevos (`*_extra_test.go`, `*_hardening_test.go`).
  - **Regla:** nadie modifica pruebas existentes sin autorización.
- **Configuración:**
  - `config.Load(getenv)` (`backend/internal/platform/config/config.go:54`) reporta todos los errores y nombra cada variable faltante o inválida.
  - `DATABASE_URL` y `PUBLIC_ORIGIN` son obligatorias. `PUBLIC_ORIGIN` debe ser un origen exacto, en la misma forma en que lo envía el navegador.
  - `ENV` solo acepta `development`, `staging` o `production`.
  - Los datos de zona horaria van embebidos, y la zona por defecto es `America/Lima`.
- **Inter-module communication:** **no existe todavía**. No hay outbox, bus ni workers. El diseño de destino (§7.3) prevé eventos en PostgreSQL detrás de `shared/events.Publisher`. El doc de `TxManager` ya fija una restricción para ese futuro: los manejadores de eventos no se envuelven en `InTx`.
- **UI / styling:** N/A, no hay frontend.

## Datastores

| Store | Engine | Accessed via | Notes |
|---|---|---|---|
| Base principal | PostgreSQL 18 (`postgres:18-alpine`) | pgx v5 pool + `database.TxManager` | RLS por `organization_id`; roles `app_user` y `app_login` (`deploy/postgres/init/01-roles.sql`); en local, `docker-compose.yml` publica en `127.0.0.1:5432` |
| Correo (local) | Mailpit v1.34.1 | SMTP `localhost:1025` | Solo para desarrollo |

## Frontend / UI foundation

<!-- N/A: no frontend todavía. Solo hay bocetos de estructura en docs/superpowers/specs/2026-11-30-wa-crm-bocetos/ (movil.html, pc.html). -->

## Where things live / closest precedents

- **Módulo de negocio nuevo:** va en `backend/internal/modules/<m>/{domain,application,infrastructure,delivery}`. Todavía no hay precedente de módulo. Sus piezas de base son:
  - para escribir datos: `TxManager.InOrgTx`
  - para los errores: `apperr`
  - para HTTP: `httpserver.WriteError` y `DecodeJSON`
  - para conectarlo: `cmd/`
- **Pieza de plataforma nueva** (bus de eventos, tareas programadas): va en `backend/internal/platform/<pieza>`, con su contrato en `backend/internal/shared/<contrato>`. El modelo a seguir es `database.TxManager` + `shared/tx.Runner` (`tx.go:69`, `shared/tx/tx.go:26`).
- **Migración nueva:** `backend/migrations/00003_<descripcion>.sql`, modelada en `00001_base.sql`.
- **Prueba de integración nueva:** modelada en `backend/internal/platform/database/tx_extra_test.go`, con `testkit.NewPostgres` y skip bajo `-short`.

## Constraints & known tech-debt

- **Comunicación entre módulos:** no existe el mecanismo de eventos (outbox, despachador, workers). Es la siguiente pieza de base antes de cualquier módulo que reaccione a otro.
- **`cmd/api`:** solo sirve `/healthz`. No carga `config`, no abre el pool ni conecta la base.
- **Procesos sin implementar:** `RECEPTOR_ADDR` y `WORKERS_ADDR` existen en `config`, pero no hay ningún proceso que los use.
- **Contrato y CI:** no hay contrato OpenAPI (`backend/api/` no existe) ni CI en GitHub Actions (solo `.github/pull_request_template.md`). La validación depende de `make ci` local.
- **Docker:** las pruebas de integración y el gate de `sdd` (`require_integration: always`) requieren Docker.
- **Trabajo sin commitear en el worktree:** `tx.go` modificado y `tx_intransaction_test.go`. Es el inicio interrumpido de un accesor `InTransaction` para el bus de eventos y no forma parte de este mapa.

## Reconciliation with the authored architecture doc

No hay `docs/architecture.md`. El documento escrito a mano es la visión de producto `docs/superpowers/specs/2026-11-30-wa-crm-design.md`.

- **Coincide con lo construido:**
  - estructura del backend y capas (§7.2)
  - reglas R1–R8
  - PostgreSQL con RLS (§7.4)
  - errores uniformes
  - zona horaria `America/Lima`
- **Todavía no existe:**
  - bus de eventos y tareas en Postgres (§7.3)
  - procesos `receptor` y `workers` (§7.1)
  - módulos `auth`, `users` y `organizations` y los demás de la lista de módulos
  - contrato OpenAPI
  - frontend
  - CI en GitHub Actions
- **Sin contradicciones encontradas:** el código respeta lo que el diseño fija.
