# Fase 0 (Cimientos) Implementation Plan

> **ARCHIVADO (2026-12-01).** Este plan se escribió para el método anterior. El proyecto ahora sigue **Spec-Driven Development** con el plugin `sdd` (ver `docs/process/flujo-de-trabajo.md`).
> - Las tareas 1 a 6 ya están implementadas y revisadas.
> - Las tareas 7 a 23 **no se ejecutan desde aquí**. Sus interfaces, decisiones y casos de prueba sirven de insumo para `/sdd:specify` y `/sdd:design` de las features que las reemplazan.
> - Los pasos "Write the failing test / Run test" de cada tarea son históricos y no son instrucciones vigentes.

**Goal:** Que un negocio se registre, entre y vea la app vacía (Hoy · Chats · Clientes · Más) en celular, tablet y PC, sobre un backend modular en Go con PostgreSQL, RLS, bus de eventos y tareas en Postgres, y con el pipeline `make ci` + GitHub Actions en verde.

**Architecture:** Monolito modular en Go (`backend/`) con tres procesos (`api`, `receptor`, `workers`) y `migrate`. Los módulos (`auth`, `users`, `organizations`) tienen capas `domain → application → infrastructure/delivery`, sin dependencias cruzadas, verificadas por una prueba de arquitectura. Los eventos viajan por un outbox en PostgreSQL con despachador propio; RabbitMQ se conectará después detrás de la misma interfaz. Frontend PWA en `frontend/app` (React + TS + Tailwind + Vite).

**Tech Stack:** Go 1.27, `net/http` (ServeMux con patrones), `log/slog`, `github.com/jackc/pgx/v5`, `github.com/pressly/goose/v3`, `github.com/google/uuid`, `golang.org/x/crypto/argon2`, `gopkg.in/yaml.v3`, `github.com/testcontainers/testcontainers-go/modules/postgres`, golangci-lint. PostgreSQL 18 (`postgres:18-alpine`), Mailpit. Node 26, React, TypeScript, Tailwind v4 (`@tailwindcss/vite`), React Router, TanStack Query, `vite-plugin-pwa`, Vitest + Testing Library + MSW, Playwright. GitHub Actions.

**Spec:** `docs/superpowers/specs/2026-11-30-wa-crm-design.md` (en especial §7.2, §7.3, §7.4, §7.7 y §8). Lista de módulos y flujo: `docs/superpowers/plans/2026-11-30-plan-maestro.md`.

## Global Constraints

- Ruta del módulo Go: `github.com/ARamosA0/WP_CRM/backend`. Versión `go 1.27`.
- Estructura: `backend/{cmd,internal/{platform,modules,workers,shared},migrations,tests,api}`. Cada módulo: `domain/`, `application/`, `infrastructure/`, `delivery/` (en inglés, exactamente esos nombres).
- **Reglas de dependencia:**
  - R1: un módulo no importa otro módulo.
  - R2: `domain` no importa `application`, `infrastructure`, `delivery` ni `platform` (sí la biblioteca estándar, `shared` y librerías externas puras como `uuid`).
  - R3: `application` importa solo el `domain` del mismo módulo, `shared` y librerías externas.
  - R4: `infrastructure` no importa `delivery`.
  - R5: `platform` y `shared` no importan `modules`.
  - R6: `shared` no importa `platform`.
  - R7: solo `cmd/` e `internal/workers/` conectan módulos.
  - R8: ningún paquete fuera de `tests/` importa `github.com/testcontainers/...` (agregada en la revisión de la Tarea 4).
- **Sin RabbitMQ.** Los eventos van por `shared/events.Publisher`, implementado en Postgres.
- Zona horaria por defecto `America/Lima`. Moneda PEN. Textos visibles en español de Perú.
- Toda tabla de negocio lleva `organization_id uuid not null` y se protege con `SELECT app_enable_tenant_rls('<tabla>')`. La app se conecta con un rol que **no es superusuario y no tiene BYPASSRLS**.
- Errores de la API: `{"error":{"code":"<modulo>.<motivo>","message":"<texto en español>"}}`.
- Cookie de sesión `wacrm_session`: HttpOnly, SameSite=Lax, Secure configurable (`COOKIE_SECURE`, por defecto `true`), Path `/`, duración `SESSION_TTL` (por defecto `720h`).
- **Prohibido modificar o borrar pruebas existentes sin preguntar al dueño del producto.** Agregar pruebas nuevas sí está permitido.
- **`make ci` en verde antes de cualquier push o PR.**
- **Pruebas adversariales con otro agente antes de cada PR** (Tareas 9, 15, 20 y 23).
- **Toda interfaz se hace con el skill `frontend-design`.**
- Ramas: `main` ← `dev` ← `feature/*`. Cada hito trabaja en su worktree `.worktrees/<rama sin "feature/">` (skill `using-git-worktrees`).
- Pruebas de integración: se saltan con `-short`. `make test-unit` usa `-short` y `make test-integration` corre todo.

## Review Focus

1. **Correos con mayúsculas o espacios** (`"  Ana@Mail.COM "`) deben identificar la misma cuenta al registrarse y al ingresar. Un registro duplicado devuelve 409 `auth.email_taken`, nunca 500, y no deja un negocio huérfano. *(Tarea 12: `TestSignUp_DuplicateEmailIsConflictAndLeavesNoOrphan`).*
2. **Fuga entre negocios.** Sin `app.organization_id` fijado, una consulta devuelve cero filas, nunca todas. Insertar con el `organization_id` de otro negocio falla. *(Tarea 6: `TestNoOrgSet_SeesNothing`, `TestInsertForOtherOrg_IsRejected`).*
3. **Horarios en el borde.** A las 20:00 exactas un negocio que cierra a las 20:00 está cerrado. Un intervalo que termina a las 24:00 está abierto a las 23:59. Un instante en UTC se evalúa en hora de Lima. *(Tarea 10: `TestIsOpenAt_*`).*
4. **Despacho concurrente y caídas.** Dos despachadores nunca procesan dos veces la misma entrega. Un manejador que entra en pánico cuenta como fallo y no tumba el proceso. Una entrega tomada por un proceso que murió se recupera al vencer su plazo. *(Tarea 7: `TestDispatch_ConcurrentDispatchersDoNotDoubleProcess`, `TestDispatch_PanicIsRecordedAsFailure`, `TestDispatch_ExpiredLeaseIsReclaimed`).*
5. **Sesiones y CSRF.** Una cookie vencida, inventada o cerrada devuelve 401. Una petición que modifica datos con un `Origin` ajeno devuelve 403 `auth.bad_origin`. *(Tarea 13: `TestMe_WithExpiredOrUnknownCookie_Is401`, `TestMutatingRequest_WithForeignOrigin_IsForbidden`).*

---

## Hito A: `feature/fase0-backend-base`

### Task 1: Flujo de trabajo, rama `dev` y protocolo adversarial

**Files:**
- Modify: `.gitignore` (raíz)
- Create: `docs/process/flujo-de-trabajo.md`
- Create: `docs/process/adversarial-testing.md`
- Create: `.github/pull_request_template.md`

**Interfaces:**
- Produces: el prompt del agente adversarial (sección "Prompt" de `adversarial-testing.md`), que usan las Tareas 9, 15, 20 y 23.

- [ ] **Step 1: Asegurar que `dev` existe en `origin`.**
  - La rama `dev` local ya se creó desde `main` junto con los documentos de diseño.
  - Publicarla requiere autorización del dueño del producto, porque es un push.
  - El PR `docs/diseno-y-planes` → `dev` debe estar integrado antes de empezar.

Run: `git push -u origin dev`
Expected: `branch 'dev' set up to track 'origin/dev'`.

- [ ] **Step 2: Crear el worktree del hito** con el skill `using-git-worktrees`: rama `feature/fase0-backend-base` desde `dev`, en `.worktrees/fase0-backend-base`.

- [ ] **Step 3: Completar `.gitignore`** con: `.superpowers/`, `.worktrees/`, `node_modules/`, `dist/`, `coverage/`, `playwright-report/`, `test-results/`, `.env`, `.env.*`, `!.env.example`, `backend/bin/`.

- [ ] **Step 4: Escribir `docs/process/flujo-de-trabajo.md`** con los 8 pasos de §3 del plan maestro, copiados textualmente.

- [ ] **Step 5: Escribir `docs/process/adversarial-testing.md`** con tres secciones:
  - **Cuándo:** antes de cada PR, con `make ci` ya en verde.
  - **Prompt** (texto fijo para el agente, con marcadores):

    ```
    Eres un ingeniero de QA adversarial. Tu objetivo es ROMPER el cambio descrito, no aprobarlo.
    Contexto: {SECCIONES_DEL_DISEÑO} y {TAREAS_DEL_PLAN}. Diff: `git diff dev...HEAD`.
    Reglas:
    1. Escribe pruebas NUEVAS solo en backend/tests/adversarial/{FEATURE}/ o frontend/app/tests/adversarial/{FEATURE}/.
    2. No modifiques código de producción ni pruebas existentes.
    3. Ataca como mínimo: entradas inválidas o extremas, duplicados y desorden, fugas entre negocios (RLS), concurrencia,
       zonas horarias y horario del negocio, emojis y Unicode, límites de tamaño, sesiones y orígenes.
    4. Ejecuta tus pruebas y entrega un reporte: tabla (prueba | ataque | resultado PASA/FALLA | evidencia),
       más las fallas ordenadas por gravedad.
    ```

  - **Después:**
    - Toda prueba adversarial que falle es un defecto: se corrige el código de producción, nunca la prueba.
    - Las pruebas adversariales quedan en el suite y se rigen por la regla de no modificar pruebas sin preguntar.
    - El reporte se pega en el PR.

- [ ] **Step 6: Escribir `.github/pull_request_template.md`** con estas casillas:
  - [ ] `make ci` en verde (pegar resumen)
  - [ ] Pruebas adversariales ejecutadas (pegar reporte)
  - [ ] Ninguna prueba existente modificada sin autorización
  - [ ] Interfaces hechas con `frontend-design` (si aplica)
  - [ ] Sección del diseño y tareas del plan implementadas

- [ ] **Step 7: Commit**

```bash
git add .gitignore docs/process .github/pull_request_template.md
git commit -m "docs: flujo de trabajo, protocolo adversarial y plantilla de PR"
```

### Task 2: Esqueleto del backend y `/healthz`

**Files:**
- Create: `backend/go.mod`, `backend/cmd/api/main.go`, `backend/internal/platform/httpserver/server.go`, `backend/.golangci.yml`, `Makefile` (raíz)
- Test: `backend/internal/platform/httpserver/server_test.go`

**Interfaces:**
- Produces:
  - `httpserver.New(logger *slog.Logger) *Server`
  - `(*Server) Handle(pattern string, h http.Handler)`
  - `(*Server) Handler() http.Handler`
  - `(*Server) Routes() []string` (patrones registrados, en orden)
  - `httpserver.WriteJSON(w http.ResponseWriter, status int, v any)`
  - `GET /healthz` → 200 `{"status":"ok"}`

- [ ] **Step 1: Write the failing test**

```go
func TestHealthz_ReturnsOK(t *testing.T) {
	srv := httpserver.New(slog.New(slog.DiscardHandler))
	rec := httptest.NewRecorder()
	srv.Handler().ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/healthz", nil))
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200", rec.Code)
	}
	if ct := rec.Header().Get("Content-Type"); ct != "application/json" {
		t.Fatalf("content-type = %q", ct)
	}
	if got := strings.TrimSpace(rec.Body.String()); got != `{"status":"ok"}` {
		t.Fatalf("body = %s", got)
	}
}

func TestRoutes_ListsRegisteredPatterns(t *testing.T) {
	srv := httpserver.New(slog.New(slog.DiscardHandler))
	srv.Handle("GET /api/x", http.NotFoundHandler())
	got := srv.Routes()
	want := []string{"GET /healthz", "GET /api/x"}
	if !slices.Equal(got, want) {
		t.Fatalf("routes = %v, want %v", got, want)
	}
}
```

- [ ] **Step 2: Run test to verify it fails**

Run: `cd backend && go test ./internal/platform/httpserver/ -run 'TestHealthz|TestRoutes' -v`
Expected: FAIL (el paquete no existe o `undefined: httpserver.New`).

- [ ] **Step 3: Implementar** `server.go` (`New` registra `GET /healthz`) y `cmd/api/main.go`, que escucha en `HTTP_ADDR` (por defecto `:8080`) con apagado ordenado ante SIGTERM.

- [ ] **Step 4: Crear `Makefile` raíz** con los objetivos:
  - `fmt-check`: falla si `gofmt -l backend` imprime algo.
  - `vet`: `cd backend && go vet ./...`
  - `lint`: `cd backend && golangci-lint run`
  - `test-unit`: `cd backend && go test -short ./...`
  - `ci`: `fmt-check vet lint test-unit`. Las tareas siguientes agregan objetivos a `ci`.

  `.golangci.yml` (v2): linters `govet`, `staticcheck`, `errcheck`, `ineffassign`, `unused`, `gosec`, `revive`.

- [ ] **Step 5: Run tests**

Run: `make ci`
Expected: PASS, sin salida de lint.

- [ ] **Step 6: Commit** — `git commit -m "feat(platform): servidor HTTP base con /healthz"`

### Task 3: Prueba de arquitectura (R1–R7)

**Files:**
- Create: `backend/tests/architecture/rules.go`
- Test: `backend/tests/architecture/rules_test.go`, `backend/tests/architecture/arch_test.go`

**Interfaces:**
- Produces (paquete `architecture`):
  - `type Pkg struct{ Path string; Imports []string }`
  - `type Violation struct{ Pkg, Import, Rule string }`
  - `func Check(module string, pkgs []Pkg) []Violation` (ordenado por `Pkg`, luego `Import`)
  - `func LoadPackages(t *testing.T, dir string) []Pkg` (ejecuta `go list -json ./...` en `dir` y usa `Imports`, no `TestImports`)

- [ ] **Step 1: Write the failing tests**

```go
const mod = "github.com/ARamosA0/WP_CRM/backend"

func p(s string) string { return mod + "/internal/" + s }

func TestCheck_Rules(t *testing.T) {
	cases := []struct {
		name, pkg, imp, rule string
	}{
		{"R1 módulo importa otro módulo", p("modules/sales/application"), p("modules/leads/domain"), "R1"},
		{"R2 domain importa application", p("modules/leads/domain"), p("modules/leads/application"), "R2"},
		{"R2 domain importa platform", p("modules/leads/domain"), p("platform/database"), "R2"},
		{"R3 application importa infrastructure", p("modules/leads/application"), p("modules/leads/infrastructure"), "R3"},
		{"R3 application importa platform", p("modules/leads/application"), p("platform/eventbus"), "R3"},
		{"R4 infrastructure importa delivery", p("modules/leads/infrastructure"), p("modules/leads/delivery"), "R4"},
		{"R5 platform importa modules", p("platform/httpserver"), p("modules/auth/delivery"), "R5"},
		{"R5 shared importa modules", p("shared/events"), p("modules/auth/domain"), "R5"},
		{"R6 shared importa platform", p("shared/notifications"), p("platform/config"), "R6"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			got := architecture.Check(mod, []architecture.Pkg{{Path: c.pkg, Imports: []string{c.imp}}})
			want := []architecture.Violation{{Pkg: c.pkg, Import: c.imp, Rule: c.rule}}
			if !reflect.DeepEqual(got, want) {
				t.Fatalf("got %+v, want %+v", got, want)
			}
		})
	}
}

func TestCheck_AllowedImports(t *testing.T) {
	pkgs := []architecture.Pkg{
		{Path: mod + "/cmd/api", Imports: []string{p("modules/auth/delivery"), p("modules/users/application")}},
		{Path: p("workers"), Imports: []string{p("modules/organizations/delivery")}},
		{Path: p("modules/auth/delivery"), Imports: []string{p("modules/auth/application"), p("modules/auth/domain"), p("platform/httpserver"), p("shared/apperr")}},
		{Path: p("modules/auth/infrastructure"), Imports: []string{p("modules/auth/domain"), p("modules/auth/application"), p("platform/database")}},
		{Path: p("modules/auth/application"), Imports: []string{p("modules/auth/domain"), p("shared/tx"), "github.com/google/uuid"}},
		{Path: p("modules/auth/domain"), Imports: []string{p("shared/apperr"), "time", "github.com/google/uuid"}},
		{Path: p("platform/httpserver"), Imports: []string{p("shared/apperr")}},
	}
	if got := architecture.Check(mod, pkgs); len(got) != 0 {
		t.Fatalf("violaciones inesperadas: %+v", got)
	}
}
```

```go
// arch_test.go
func TestRepositoryRespectsArchitecture(t *testing.T) {
	pkgs := architecture.LoadPackages(t, "../..")
	if v := architecture.Check(mod, pkgs); len(v) != 0 {
		t.Fatalf("violaciones de arquitectura: %+v", v)
	}
}
```

- [ ] **Step 2: Run test to verify it fails**

Run: `cd backend && go test ./tests/architecture/ -v`
Expected: FAIL (`undefined: architecture.Check`).

- [ ] **Step 3: Implementar** `Check` (clasifica cada ruta por prefijo: `internal/modules/<m>/<capa>`, `internal/platform`, `internal/shared`, `internal/workers` y `cmd`) y `LoadPackages`.

- [ ] **Step 4: Run tests**

Run: `cd backend && go test ./tests/architecture/ -v`
Expected: PASS.

- [ ] **Step 5: Agregar el objetivo `arch`** (`cd backend && go test ./tests/architecture/...`) a `ci`. Correr `make ci`: PASS.

- [ ] **Step 6: Commit** — `git commit -m "test(arch): reglas de dependencia R1-R7 verificadas en CI"`

### Task 4: Configuración, PostgreSQL, migraciones y `testkit`

**Files:**
- Create: `backend/internal/platform/config/config.go`, `backend/internal/platform/database/postgres.go`, `backend/internal/platform/database/migrate.go`, `backend/migrations/embed.go`, `backend/migrations/00001_base.sql`, `backend/cmd/migrate/main.go`, `backend/tests/testkit/postgres.go`, `docker-compose.yml` (raíz, servicios `db` y `mailpit`), `.env.example`
- Test: `backend/internal/platform/config/config_test.go`, `backend/internal/platform/database/migrate_test.go`

**Interfaces:**
- Produces:
  - `config.Load(getenv func(string) string) (config.Config, error)`, donde `Config{Env, HTTPAddr, ReceptorAddr, WorkersAddr, DatabaseURL, MigrationsDatabaseURL, DefaultTimezone string; SessionTTL time.Duration; CookieSecure bool; PublicOrigin, SMTPAddr, MailFrom string}`
  - `database.Open(ctx context.Context, url string) (*pgxpool.Pool, error)`
  - `database.Migrate(ctx context.Context, ownerURL string) error` (goose con `migrations.FS`)
  - `testkit.NewPostgres(t *testing.T) *testkit.DB`, con `DB{Owner, App *pgxpool.Pool; OwnerURL, AppURL string}`. Arranca un solo contenedor `postgres:18-alpine` por proceso, migra una base plantilla una vez, crea el rol `app_login` (LOGIN, miembro de `app_user`) y devuelve por prueba una base nueva `CREATE DATABASE … TEMPLATE`, que se borra al terminar.

- [ ] **Step 1: Write the failing tests**

```go
func TestLoad_DefaultsAndRequired(t *testing.T) {
	env := map[string]string{"DATABASE_URL": "postgres://app", "MIGRATIONS_DATABASE_URL": "postgres://owner", "PUBLIC_ORIGIN": "http://localhost:5173"}
	cfg, err := config.Load(func(k string) string { return env[k] })
	if err != nil { t.Fatal(err) }
	if cfg.HTTPAddr != ":8080" || cfg.ReceptorAddr != ":8081" || cfg.WorkersAddr != ":8082" { t.Fatalf("addrs = %+v", cfg) }
	if cfg.DefaultTimezone != "America/Lima" { t.Fatalf("tz = %q", cfg.DefaultTimezone) }
	if cfg.SessionTTL != 720*time.Hour || !cfg.CookieSecure { t.Fatalf("sesión = %v %v", cfg.SessionTTL, cfg.CookieSecure) }

	_, err = config.Load(func(string) string { return "" })
	if err == nil || !strings.Contains(err.Error(), "DATABASE_URL") { t.Fatalf("err = %v", err) }
}

func TestMigrate_IsIdempotentAndCreatesRLSHelper(t *testing.T) {
	if testing.Short() { t.Skip("integración") }
	db := testkit.NewPostgres(t)
	if err := database.Migrate(context.Background(), db.OwnerURL); err != nil { t.Fatal(err) }
	var n int
	if err := db.Owner.QueryRow(context.Background(), `select count(*) from pg_proc where proname in ('app_enable_tenant_rls','app_current_org')`).Scan(&n); err != nil { t.Fatal(err) }
	if n != 2 { t.Fatalf("funciones = %d, want 2", n) }
}

func TestAppRole_CannotBypassRLS(t *testing.T) {
	if testing.Short() { t.Skip("integración") }
	db := testkit.NewPostgres(t)
	var super, bypass bool
	if err := db.App.QueryRow(context.Background(), `select rolsuper, rolbypassrls from pg_roles where rolname = current_user`).Scan(&super, &bypass); err != nil { t.Fatal(err) }
	if super || bypass { t.Fatalf("rol de la app: super=%v bypass=%v", super, bypass) }
}
```

- [ ] **Step 2: Run tests to verify they fail**

Run: `cd backend && go test ./internal/platform/config/ ./internal/platform/database/ -v`
Expected: FAIL (`undefined: config.Load`).

- [ ] **Step 3: Implementar.** `00001_base.sql` fija estas decisiones (es SQL que las pruebas no determinan por completo):

```sql
-- +goose Up
DO $$ BEGIN
  IF NOT EXISTS (SELECT 1 FROM pg_roles WHERE rolname = 'app_user') THEN
    CREATE ROLE app_user NOLOGIN NOSUPERUSER NOBYPASSRLS;
  END IF;
END $$;
GRANT USAGE ON SCHEMA public TO app_user;
ALTER DEFAULT PRIVILEGES IN SCHEMA public GRANT SELECT, INSERT, UPDATE, DELETE ON TABLES TO app_user;
ALTER DEFAULT PRIVILEGES IN SCHEMA public GRANT USAGE, SELECT ON SEQUENCES TO app_user;

CREATE FUNCTION app_current_org() RETURNS uuid LANGUAGE sql STABLE
AS $$ SELECT nullif(current_setting('app.organization_id', true), '')::uuid $$;

CREATE FUNCTION app_enable_tenant_rls(tbl regclass) RETURNS void LANGUAGE plpgsql AS $$
BEGIN
  EXECUTE format('ALTER TABLE %s ENABLE ROW LEVEL SECURITY', tbl);
  EXECUTE format('ALTER TABLE %s FORCE ROW LEVEL SECURITY', tbl);
  EXECUTE format('CREATE POLICY tenant_isolation ON %s USING (organization_id = app_current_org()) WITH CHECK (organization_id = app_current_org())', tbl);
END $$;
-- +goose Down
DROP FUNCTION app_enable_tenant_rls(regclass);
DROP FUNCTION app_current_org();
```

`docker-compose.yml`:
- `db`: `postgres:18-alpine`, puerto 5432, script de inicio que crea `app_login` con `GRANT app_user TO app_login`.
- `mailpit`: `axllent/mailpit`, puertos 1025 y 8025.

- [ ] **Step 4: Run tests**

Run: `make test-unit && cd backend && go test ./internal/platform/... -v`
Expected: PASS (las de integración requieren Docker).

- [ ] **Step 5: Agregar a `Makefile`:**
  - `test-integration`: `cd backend && go test ./...`
  - `migrate`: `cd backend && go run ./cmd/migrate`

  Incluir `test-integration` en `ci`. Correr `make ci`: PASS.

- [ ] **Step 6: Commit** — `git commit -m "feat(platform): configuración, Postgres, migraciones y testkit"`

### Task 5: Errores compartidos y respuestas HTTP

**Files:**
- Create: `backend/internal/shared/apperr/apperr.go`, `backend/internal/platform/httpserver/respond.go`
- Test: `backend/internal/shared/apperr/apperr_test.go`, `backend/internal/platform/httpserver/respond_test.go`

**Interfaces:**
- Produces:
  - `apperr.Kind`, con `KindInvalid`, `KindUnauthorized`, `KindForbidden`, `KindNotFound`, `KindConflict`, `KindRateLimited` y `KindInternal`
  - `type apperr.Error struct{ Kind Kind; Code, Message string; Err error }`, que implementa `error` y `Unwrap`
  - Constructores `apperr.Invalid(code, msg string) *Error` y sus equivalentes `Unauthorized`, `Forbidden`, `NotFound`, `Conflict` y `RateLimited`
  - `apperr.KindOf(err error) Kind`
  - `httpserver.WriteError(w http.ResponseWriter, logger *slog.Logger, err error)`
  - `httpserver.DecodeJSON(r *http.Request, dst any) error`: rechaza cuerpos de más de 1 MiB con `request.too_large` y campos desconocidos con `request.invalid_json`

- [ ] **Step 1: Write the failing tests**

```go
func TestWriteError_MapsKindsToStatusAndBody(t *testing.T) {
	cases := []struct {
		err          error
		status       int
		code, msg    string
	}{
		{apperr.Invalid("x.invalid", "Dato inválido"), 400, "x.invalid", "Dato inválido"},
		{apperr.Unauthorized("auth.required", "Inicia sesión"), 401, "auth.required", "Inicia sesión"},
		{apperr.Forbidden("x.forbidden", "Sin permiso"), 403, "x.forbidden", "Sin permiso"},
		{apperr.NotFound("x.not_found", "No existe"), 404, "x.not_found", "No existe"},
		{apperr.Conflict("x.conflict", "Ya existe"), 409, "x.conflict", "Ya existe"},
		{apperr.RateLimited("x.slow", "Espera"), 429, "x.slow", "Espera"},
		{errors.New("pgx: conexión rota"), 500, "internal", "Ocurrió un error inesperado. Intenta de nuevo."},
	}
	for _, c := range cases {
		rec := httptest.NewRecorder()
		httpserver.WriteError(rec, slog.New(slog.DiscardHandler), c.err)
		var body struct{ Error struct{ Code, Message string } }
		_ = json.Unmarshal(rec.Body.Bytes(), &body)
		if rec.Code != c.status || body.Error.Code != c.code || body.Error.Message != c.msg {
			t.Errorf("%v → %d %+v", c.err, rec.Code, body)
		}
	}
}

func TestKindOf_UnwrapsWrappedErrors(t *testing.T) {
	err := fmt.Errorf("repo: %w", apperr.NotFound("a.b", "c"))
	if apperr.KindOf(err) != apperr.KindNotFound { t.Fatal("no desenvuelve") }
	if apperr.KindOf(errors.New("x")) != apperr.KindInternal { t.Fatal("desconocido debe ser interno") }
}

func TestDecodeJSON_RejectsUnknownFieldsAndHugeBodies(t *testing.T) {
	var dst struct{ Name string `json:"name"` }
	r := httptest.NewRequest("POST", "/", strings.NewReader(`{"name":"a","extra":1}`))
	if apperr.KindOf(httpserver.DecodeJSON(r, &dst)) != apperr.KindInvalid { t.Fatal("campo desconocido aceptado") }
	big := `{"name":"` + strings.Repeat("a", 1<<20) + `"}`
	r = httptest.NewRequest("POST", "/", strings.NewReader(big))
	err := httpserver.DecodeJSON(r, &dst)
	var ae *apperr.Error
	if !errors.As(err, &ae) || ae.Code != "request.too_large" { t.Fatalf("err = %v", err) }
}
```

- [ ] **Step 2: Run test to verify it fails** — `cd backend && go test ./internal/shared/apperr/ ./internal/platform/httpserver/ -v` → FAIL.
- [ ] **Step 3: Implementar.** Los errores internos se registran con `logger.Error` y nunca exponen su texto.
- [ ] **Step 4: Run tests** — `make ci` → PASS.
- [ ] **Step 5: Commit** — `git commit -m "feat(shared): errores de dominio y respuestas HTTP uniformes"`

### Task 6: Transacciones con RLS

**Files:**
- Create: `backend/internal/shared/tx/tx.go`, `backend/internal/platform/database/tx.go`
- Test: `backend/internal/platform/database/tx_test.go`

**Interfaces:**
- Produces:
  - `type tx.Runner interface { InTx(ctx context.Context, fn func(ctx context.Context) error) error; InOrgTx(ctx context.Context, orgID uuid.UUID, fn func(ctx context.Context) error) error }`
  - `database.NewTxManager(pool *pgxpool.Pool) *TxManager` (implementa `tx.Runner`)
  - `(*TxManager) Q(ctx context.Context) Querier`: devuelve la transacción del contexto o el pool. `Querier` tiene `Exec`, `Query` y `QueryRow` de pgx.
  - `InOrgTx` ejecuta `select set_config('app.organization_id', $1, true)`. Un `InTx` o `InOrgTx` anidado reutiliza la transacción externa. Un `InOrgTx` anidado con otra organización devuelve error.

- [ ] **Step 1: Write the failing tests** (cada prueba crea su tabla con el rol dueño)

```go
func setupProbe(t *testing.T, db *testkit.DB) {
	t.Helper()
	ctx := context.Background()
	for _, q := range []string{
		`create table rls_probe(id uuid primary key, organization_id uuid not null)`,
		`select app_enable_tenant_rls('rls_probe')`,
	} {
		if _, err := db.Owner.Exec(ctx, q); err != nil { t.Fatal(err) }
	}
}

func TestInOrgTx_OnlySeesOwnRows(t *testing.T) {
	if testing.Short() { t.Skip("integración") }
	db := testkit.NewPostgres(t); setupProbe(t, db)
	m := database.NewTxManager(db.App)
	a, b := uuid.New(), uuid.New()
	ctx := context.Background()
	for _, org := range []uuid.UUID{a, b} {
		err := m.InOrgTx(ctx, org, func(ctx context.Context) error {
			_, err := m.Q(ctx).Exec(ctx, `insert into rls_probe values ($1,$2)`, uuid.New(), org)
			return err
		})
		if err != nil { t.Fatal(err) }
	}
	var n int
	_ = m.InOrgTx(ctx, a, func(ctx context.Context) error {
		return m.Q(ctx).QueryRow(ctx, `select count(*) from rls_probe`).Scan(&n)
	})
	if n != 1 { t.Fatalf("org A ve %d filas, want 1", n) }
}

func TestNoOrgSet_SeesNothing(t *testing.T) {
	// con datos de dos orgs insertados vía InOrgTx:
	// m.InTx(...) select count(*) from rls_probe → 0
}

func TestInsertForOtherOrg_IsRejected(t *testing.T) {
	// InOrgTx(a): insert ... organization_id = b → err != nil y contiene "row-level security"
}

func TestInTx_RollsBackOnError(t *testing.T) {
	// InOrgTx(a): insert y luego return errors.New("x") → después count(*) en org a == 0
}

func TestNestedInOrgTx_WithDifferentOrg_Fails(t *testing.T) {
	// InOrgTx(a, func(ctx){ return m.InOrgTx(ctx, b, ...) }) → err != nil
}
```

- [ ] **Step 2: Run test to verify it fails** — `cd backend && go test ./internal/platform/database/ -run 'TestInOrgTx|TestNoOrg|TestInsertFor|TestInTx|TestNested' -v` → FAIL.
- [ ] **Step 3: Implementar `TxManager`.** La transacción viaja en el contexto con una clave privada.
- [ ] **Step 4: Run tests** — `make ci` → PASS.
- [ ] **Step 5: Commit** — `git commit -m "feat(platform): transacciones con aislamiento por negocio (RLS)"`

### Task 7: Bus de eventos en PostgreSQL

**Files:**
- Create: `backend/internal/shared/events/events.go`, `backend/migrations/00003_eventbus.sql`, `backend/internal/platform/eventbus/publisher.go`, `backend/internal/platform/eventbus/dispatcher.go`
- Test: `backend/internal/platform/eventbus/eventbus_test.go`

**Interfaces:**
- Produces:
  - `type events.Event struct{ ID uuid.UUID; Type string; OrganizationID uuid.UUID; PartitionKey string; OccurredAt time.Time; Payload json.RawMessage }`
  - `events.New(typ string, org uuid.UUID, partitionKey string, payload any) (Event, error)`
  - `type events.Publisher interface{ Publish(ctx context.Context, evs ...Event) error }`
  - `type events.Handler func(ctx context.Context, ev Event) error`
  - `eventbus.NewPublisher(m *database.TxManager) *Publisher`: `Publish` sin transacción en el contexto devuelve `eventbus.ErrNoTransaction`
  - `eventbus.NewDispatcher(pool *pgxpool.Pool, opts eventbus.Options) *Dispatcher`, con `Options{BatchSize int (20); MaxAttempts int (8); Lease time.Duration (5m); Backoff func(attempt int) time.Duration (min(2^attempt s, 1h)); Now func() time.Time; Logger *slog.Logger}`
  - `(*Dispatcher) Subscribe(handlerName, eventType string, h events.Handler)`
  - `(*Dispatcher) FanOut(ctx) (int, error)`
  - `(*Dispatcher) ProcessBatch(ctx) (int, error)`
  - `(*Dispatcher) Run(ctx) error` (FanOut + ProcessBatch en ciclo cada 500 ms; termina al cancelar el contexto)
- Tablas:
  - `outbox_events(seq bigserial pk, id uuid unique, type text, organization_id uuid null, partition_key text not null default '', occurred_at timestamptz, payload jsonb, fanned_out_at timestamptz null)`
  - `event_deliveries(id bigserial pk, event_seq bigint references outbox_events, handler text, partition_key text, status text check in ('pending','processing','done','dead'), attempts int default 0, next_attempt_at timestamptz, locked_until timestamptz null, last_error text null, unique(event_seq, handler))`
  - Ambas sin RLS: son tablas de plataforma.
- **Regla de toma:**
  - Una entrega `pending` con `next_attempt_at <= now`, o `processing` con `locked_until < now`, se puede tomar **solo si** no existe otra entrega del mismo `handler` y la misma `partition_key` (no vacía) con `event_seq` menor y estado `pending` o `processing`.
  - Las entregas `dead` no bloquean.
  - La toma usa `FOR UPDATE SKIP LOCKED`.
  - El manejador corre **fuera** de la transacción de toma.

- [ ] **Step 1: Write the failing tests**

```go
func publish(t *testing.T, m *database.TxManager, p *eventbus.Publisher, typ, key string) uuid.UUID {
	t.Helper()
	ev, _ := events.New(typ, uuid.Nil, key, map[string]string{"k": key})
	if err := m.InTx(context.Background(), func(ctx context.Context) error { return p.Publish(ctx, ev) }); err != nil { t.Fatal(err) }
	return ev.ID
}

func TestPublish_RequiresTransaction(t *testing.T) {
	// p.Publish(context.Background(), ev) → errors.Is(err, eventbus.ErrNoTransaction)
}

func TestPublish_RolledBackTxProducesNoDelivery(t *testing.T) {
	// InTx: Publish y luego return errors.New("x"); FanOut+ProcessBatch → el manejador se llamó 0 veces
}

func TestDispatch_DeliversOncePerHandler(t *testing.T) {
	// dos manejadores ("h1","h2") suscritos a "prueba.creada"; publish 1 evento;
	// FanOut; ProcessBatch dos veces → llamadas h1 == 1 y h2 == 1
}

func TestDispatch_RetriesWithBackoffThenDead(t *testing.T) {
	// manejador siempre falla; Options{MaxAttempts: 3, Now: reloj falso};
	// tras cada ProcessBatch, avanzar el reloj más allá de Backoff(attempt);
	// después de 3 intentos: select status, attempts → "dead", 3; un cuarto ProcessBatch no llama al manejador
}

func TestDispatch_PanicIsRecordedAsFailure(t *testing.T) {
	// manejador hace panic("boom") → ProcessBatch devuelve err == nil;
	// la entrega queda status = 'pending', attempts = 1, last_error contiene "boom"
}

func TestDispatch_PreservesOrderWithinPartition(t *testing.T) {
	// publish e1 y e2 con partition_key "conv-1"; el manejador falla la 1.ª vez con e1;
	// ProcessBatch → e2 NO se procesa; avanzar el reloj; ProcessBatch → orden observado == [e1, e2]
	// otra partición "conv-2" no queda bloqueada por "conv-1"
}

func TestDispatch_ConcurrentDispatchersDoNotDoubleProcess(t *testing.T) {
	// 100 eventos con particiones distintas; dos Dispatcher sobre el mismo pool procesando en paralelo
	// hasta vaciar → cada ID se ve exactamente 1 vez (map[uuid]int con mutex, todos == 1)
}

func TestDispatch_ExpiredLeaseIsReclaimed(t *testing.T) {
	// forzar una entrega a status='processing', locked_until = now-1s → ProcessBatch la procesa (llamadas == 1)
}
```

- [ ] **Step 2: Run test to verify it fails** — `cd backend && go test ./internal/platform/eventbus/ -v` → FAIL.
- [ ] **Step 3: Implementar** según las interfaces y la regla de toma.
- [ ] **Step 4: Run tests** — `cd backend && go test -race ./internal/platform/eventbus/ -count=3 -v` → PASS las 3 veces. Después, `make ci` → PASS.
- [ ] **Step 5: Commit** — `git commit -m "feat(platform): bus de eventos con outbox, reintentos y orden por partición"`

### Task 8: Tareas programadas y proceso `workers`

**Files:**
- Create: `backend/internal/shared/jobs/jobs.go`, `backend/migrations/00004_jobs.sql`, `backend/internal/platform/jobs/scheduler.go`, `backend/internal/platform/jobs/runner.go`, `backend/internal/workers/workers.go`, `backend/cmd/workers/main.go`
- Test: `backend/internal/platform/jobs/jobs_test.go`, `backend/internal/workers/workers_test.go`

**Interfaces:**
- Produces:
  - `type jobs.Job struct{ Kind string; OrganizationID uuid.UUID; RunAt time.Time; Payload json.RawMessage; DedupeKey string }`
  - `type jobs.Scheduler interface{ Schedule(ctx context.Context, j Job) error; Cancel(ctx context.Context, dedupeKey string) error }`. `Schedule` exige una transacción en el contexto. Si ya existe una tarea `pending` con la misma `DedupeKey`, la nueva se ignora sin error.
  - `platformjobs.NewScheduler(m *database.TxManager) *Scheduler`
  - `platformjobs.NewRunner(pool *pgxpool.Pool, opts Options) *Runner`, con `Options` iguales a las del despachador
  - `(*Runner) Register(kind string, h func(ctx context.Context, j jobs.Job) error)`
  - `(*Runner) RunDue(ctx) (int, error)`
  - `(*Runner) Periodic(name string, every time.Duration, fn func(ctx context.Context) error)`: se ejecuta como máximo una vez por intervalo entre todas las instancias, usando `pg_try_advisory_xact_lock(hashtext(name))` y la tabla `periodic_runs(name pk, last_run_at)`
  - `(*Runner) Run(ctx) error`
  - `workers.New(d *eventbus.Dispatcher, r *platformjobs.Runner, logger *slog.Logger) *Workers`
  - `(*Workers) Run(ctx) error`: corre ambos ciclos y termina en ≤ 5 s al cancelar el contexto
  - `cmd/workers` expone `GET /healthz` en `WORKERS_ADDR`
- Tablas:
  - `scheduled_jobs(id bigserial pk, kind text, organization_id uuid null, run_at timestamptz, payload jsonb, dedupe_key text null, status text, attempts int, next_attempt_at timestamptz, locked_until timestamptz null, last_error text null)`, con índice único parcial sobre `dedupe_key` donde `status = 'pending'`
  - `periodic_runs`

- [ ] **Step 1: Write the failing tests**

```go
func TestRunDue_RunsOnlyDueJobsOnce(t *testing.T) {
	// programar j1 run_at=now-1s y j2 run_at=now+1h; RunDue dos veces → llamadas j1 == 1, j2 == 0
}
func TestSchedule_DedupeKeyIgnoresSecond(t *testing.T) {
	// dos Schedule con DedupeKey "sin-respuesta:conv-1" → count(*) where status='pending' == 1
}
func TestCancel_PreventsRun(t *testing.T) {
	// Schedule y luego Cancel(dedupeKey) → RunDue no llama al manejador
}
func TestRunDue_FailureRetriesThenDead(t *testing.T) {
	// igual que el despachador: MaxAttempts 3 → status 'dead'
}
func TestPeriodic_RunsOncePerIntervalAcrossRunners(t *testing.T) {
	// dos Runner con Periodic("vencimientos", time.Hour, fn) y el mismo reloj; RunDue en ambos → fn llamada 1 vez;
	// reloj +61 min → una llamada más (total 2)
}
func TestWorkers_StopsWithinFiveSecondsOnCancel(t *testing.T) {
	// ctx, cancel := context.WithCancel; go w.Run(ctx); cancel(); debe retornar en < 5 s
}
```

- [ ] **Step 2: Run test to verify it fails** — `cd backend && go test ./internal/platform/jobs/ ./internal/workers/ -v` → FAIL.
- [ ] **Step 3: Implementar.**
- [ ] **Step 4: Run tests** — `cd backend && go test -race ./internal/platform/jobs/ ./internal/workers/ -v` y `make ci` → PASS.
- [ ] **Step 5: Commit** — `git commit -m "feat(platform): tareas programadas, periódicas y proceso workers"`

### Task 9: Pruebas adversariales y PR del Hito A

- [ ] **Step 1: `make ci`** → PASS. Guardar el resumen.
- [ ] **Step 2: Lanzar el agente adversarial** con el prompt de `docs/process/adversarial-testing.md`:
  - `{SECCIONES_DEL_DISEÑO}`: §7.2, §7.3 y §7.4.
  - `{TAREAS_DEL_PLAN}`: Tareas 2 a 8.
  - `{FEATURE}`: `fase0-backend-base`.

  Ataques mínimos: entregas con 10.000 eventos; `PartitionKey` con emojis; `MaxAttempts = 0`; reloj que retrocede; tarea programada con `RunAt` en el año 1970; `InOrgTx` con `uuid.Nil`.
- [ ] **Step 3: Corregir el código** por cada prueba adversarial que falle. **No editar pruebas adversariales sin preguntar.**
- [ ] **Step 4: `make ci`** → PASS.
- [ ] **Step 5: Push y PR** `feature/fase0-backend-base` → `dev`, con la plantilla, el reporte adversarial y el resumen de `make ci`.

Run: `git push -u origin feature/fase0-backend-base && gh pr create --base dev --fill`
Expected: URL del PR. GitHub Actions empieza a funcionar en la Tarea 22; hasta entonces, la evidencia es el `make ci` local.

---

## Hito B: `feature/fase0-cuentas` (worktree `.worktrees/fase0-cuentas`, desde `dev` con el Hito A ya integrado)

### Task 10: `organizations`: dominio

**Files:**
- Create: `backend/internal/modules/organizations/domain/organization.go`, `backend/internal/modules/organizations/domain/hours.go`, `backend/internal/modules/organizations/domain/membership.go`
- Test: `backend/internal/modules/organizations/domain/hours_test.go`, `backend/internal/modules/organizations/domain/organization_test.go`

**Interfaces:**
- Produces:
  - `type BusinessType string`, con los valores `"zapateria"`, `"sastreria"`, `"bodega"`, `"tienda"` y `"otro"`, y `ParseBusinessType(s string) (BusinessType, error)` (código `organization.business_type_invalid`)
  - `type Clock int` (minutos desde la medianoche, 0..1440) y `ParseClock("09:30") (Clock, error)`
  - `type Interval struct{ Open, Close Clock }`
  - `type BusinessHours map[time.Weekday][]Interval`
  - `(BusinessHours) Validate() error`, con los códigos:
    - `organization.hours_invalid`: `Open >= Close` o `Close > 1440`
    - `organization.hours_overlap`
    - `organization.hours_too_many`: más de 3 intervalos por día
  - `(BusinessHours) IsOpenAt(t time.Time, loc *time.Location) bool`, con intervalos `[Open, Close)`
  - `DefaultHours()`: lunes a sábado 09:00–20:00, domingo cerrado
  - `type Organization struct{ ID uuid.UUID; Name string; BusinessType BusinessType; Timezone string; Hours BusinessHours; CreatedAt time.Time }`
  - `NewOrganization(id uuid.UUID, name string, bt BusinessType, tz string, now time.Time) (Organization, error)`:
    - Recorta el nombre. Si tiene menos de 2 o más de 80 caracteres (runas), devuelve `organization.name_invalid`.
    - Si `tz` está vacío, usa `America/Lima`. Si no se puede cargar, devuelve `organization.timezone_invalid`.
    - Usa `Hours = DefaultHours()`.
  - `type Role string` (`"owner"`, `"seller"`)
  - `type Membership struct{ OrganizationID, UserID uuid.UUID; Role Role; Available, InRotation bool }`
  - `type Repository interface{ Create(ctx, Organization) error; Get(ctx, id uuid.UUID) (Organization, error); UpdateHours(ctx, id uuid.UUID, h BusinessHours) error; AddMember(ctx, Membership) error; MembershipsOfUser(ctx, userID uuid.UUID) ([]Membership, error) }`

- [ ] **Step 1: Write the failing tests**

```go
func lima(t *testing.T) *time.Location { l, err := time.LoadLocation("America/Lima"); if err != nil { t.Fatal(err) }; return l }

func TestIsOpenAt_DefaultHoursInLima(t *testing.T) {
	h, loc := domain.DefaultHours(), lima(t)
	cases := []struct{ at string; open bool }{
		{"2026-11-30T08:59:00-05:00", false}, // lunes
		{"2026-11-30T09:00:00-05:00", true},
		{"2026-11-30T19:59:59-05:00", true},
		{"2026-11-30T20:00:00-05:00", false},
		{"2026-12-06T12:00:00-05:00", false}, // domingo
		{"2026-12-01T14:00:00Z", true},       // 09:00 en Lima, martes
	}
	for _, c := range cases {
		at, _ := time.Parse(time.RFC3339, c.at)
		if got := h.IsOpenAt(at, loc); got != c.open { t.Errorf("%s: open=%v want %v", c.at, got, c.open) }
	}
}

func TestIsOpenAt_IntervalEndingAtMidnight(t *testing.T) {
	h := domain.BusinessHours{time.Friday: {{Open: 18 * 60, Close: 1440}}}
	at, _ := time.Parse(time.RFC3339, "2026-12-04T23:59:00-05:00")
	if !h.IsOpenAt(at, lima(t)) { t.Fatal("debería estar abierto a las 23:59") }
}

func TestValidate_RejectsBadHours(t *testing.T) {
	cases := map[string]domain.BusinessHours{
		"organization.hours_invalid":  {time.Monday: {{Open: 600, Close: 600}}},
		"organization.hours_overlap":  {time.Monday: {{Open: 540, Close: 780}, {Open: 720, Close: 900}}},
		"organization.hours_too_many": {time.Monday: {{0, 60}, {60, 120}, {120, 180}, {180, 240}}},
	}
	for code, h := range cases {
		var ae *apperr.Error
		if err := h.Validate(); !errors.As(err, &ae) || ae.Code != code { t.Errorf("%s: err = %v", code, err) }
	}
}

func TestNewOrganization_TrimsNameAndDefaultsTimezone(t *testing.T) {
	o, err := domain.NewOrganization(uuid.New(), "  Zapatería Lupita  ", domain.BusinessType("zapateria"), "", time.Now())
	if err != nil || o.Name != "Zapatería Lupita" || o.Timezone != "America/Lima" { t.Fatalf("%+v %v", o, err) }
	if _, err := domain.NewOrganization(uuid.New(), "Z", "zapateria", "", time.Now()); err == nil { t.Fatal("nombre de 1 letra aceptado") }
	if _, err := domain.NewOrganization(uuid.New(), "Bodega", "bodega", "Marte/Olympus", time.Now()); err == nil { t.Fatal("tz inválida aceptada") }
}
```

- [ ] **Step 2: Run test to verify it fails** — `cd backend && go test ./internal/modules/organizations/domain/ -v` → FAIL.
- [ ] **Step 3: Implementar.**
- [ ] **Step 4: Run tests** — `make ci` → PASS (incluida la prueba de arquitectura).
- [ ] **Step 5: Commit** — `git commit -m "feat(organizations): dominio de negocio, horario y membresías"`

### Task 11: `organizations`: persistencia, casos de uso y HTTP

**Files:**
- Create:
  - `backend/migrations/00005_organizations.sql`
  - `backend/internal/modules/organizations/infrastructure/postgres_repository.go`
  - `backend/internal/modules/organizations/application/service.go`
  - `backend/internal/modules/organizations/delivery/http.go`
  - `backend/internal/shared/authctx/authctx.go`
- Test:
  - `backend/internal/modules/organizations/infrastructure/postgres_repository_test.go`
  - `backend/internal/modules/organizations/application/service_test.go`
  - `backend/internal/modules/organizations/delivery/http_test.go`

**Interfaces:**
- Consumes: `tx.Runner`, `events.Publisher`, `database.TxManager` (en infrastructure), `apperr`, `httpserver.WriteJSON`, `httpserver.WriteError` y `httpserver.DecodeJSON`
- Produces:
  - `type authctx.Principal struct{ UserID, OrganizationID uuid.UUID; Role string }`
  - `authctx.With(ctx, Principal) context.Context`
  - `authctx.From(ctx) (Principal, bool)`
  - `application.NewService(repo domain.Repository, txr tx.Runner, pub events.Publisher, now func() time.Time) *Service`
  - `(*Service) CreateOrganization(ctx, in CreateInput) (domain.Organization, error)`, con `CreateInput{ID uuid.UUID; Name, BusinessType, Timezone string; OwnerUserID uuid.UUID}`. Debe llamarse **dentro** de `InOrgTx(in.ID)`. Inserta la organización y la membresía `owner` (Available=true, InRotation=true) y publica `organizacion.creada` con payload `{"organization_id","name","business_type"}`.
  - `(*Service) Get(ctx, orgID uuid.UUID) (domain.Organization, error)`
  - `(*Service) UpdateHours(ctx, p authctx.Principal, h domain.BusinessHours) error`: solo `owner`; un `seller` recibe `organization.owner_only` (403)
  - `(*Service) MembershipsOfUser(ctx, userID uuid.UUID) ([]domain.Membership, error)`
  - `delivery.Register(srv *httpserver.Server, s *application.Service, requireSession func(http.Handler) http.Handler)`:
    - `GET /api/organization` → 200 `{"id","name","business_type","timezone","hours":{"monday":[{"open":"09:00","close":"20:00"}],...}}`
    - `PUT /api/organization/hours` (mismo formato de `hours`) → 204
- Migración:
  - `organizations`: RLS con la política `id = app_current_org()`. No usa la función común porque la tabla no tiene `organization_id`.
  - `memberships(organization_id, user_id, role, available, in_rotation, created_at, pk(organization_id,user_id))`, con `app_enable_tenant_rls('memberships')`.
  - Función `app_user_memberships(p_user uuid) RETURNS TABLE(organization_id uuid, role text) SECURITY DEFINER SET search_path = public`, con `GRANT EXECUTE … TO app_user`. Se usa al ingresar, cuando todavía no hay organización fijada.

- [ ] **Step 1: Write the failing tests**

```go
func TestCreateOrganization_PersistsOwnerAndPublishesEvent(t *testing.T) {
	// testkit; svc real; id := uuid.New(); owner := uuid.New()
	// m.InOrgTx(ctx, id, func(ctx){ _, err := svc.CreateOrganization(ctx, CreateInput{ID:id, Name:"Bodega Rosita", BusinessType:"bodega", OwnerUserID:owner}); return err })
	// InOrgTx(id): Get → Timezone "America/Lima"; MembershipsOfUser(owner) → [{id, owner, "owner", true, true}]
	// select type from outbox_events → ["organizacion.creada"]
}
func TestGet_FromAnotherOrg_IsNotFound(t *testing.T) {
	// org A creada; InOrgTx(B): Get(A) → apperr.KindOf == KindNotFound
}
func TestPutHours_AsSeller_Is403(t *testing.T) {
	// handler con un principal Role "seller" en el contexto → 403, code "organization.owner_only"
}
func TestPutHours_InvalidBody_Is400WithCode(t *testing.T) {
	// {"monday":[{"open":"10:00","close":"09:00"}]} → 400 "organization.hours_invalid"
}
func TestGetOrganization_ReturnsHoursAsHHMM(t *testing.T) {
	// GET → body.hours.monday[0] == {"open":"09:00","close":"20:00"}; body.hours.sunday == []
}
```

- [ ] **Step 2: Run test to verify it fails** — `cd backend && go test ./internal/modules/organizations/... -v` → FAIL.
- [ ] **Step 3: Implementar.**
- [ ] **Step 4: Run tests** — `make ci` → PASS.
- [ ] **Step 5: Commit** — `git commit -m "feat(organizations): persistencia con RLS, casos de uso y API"`

### Task 12: `users` y `auth`: dominio y casos de uso

**Files:**
- Create:
  - `backend/migrations/00006_users_auth.sql`
  - `backend/internal/modules/users/{domain,application,infrastructure}/…`
  - `backend/internal/modules/auth/domain/{password.go,session.go}`
  - `backend/internal/modules/auth/application/{service.go,ports.go}`
  - `backend/internal/modules/auth/infrastructure/{argon2_hasher.go,postgres_sessions.go,postgres_attempts.go,postgres_resets.go}`
  - `backend/internal/shared/notifications/mailer.go`
- Test: `backend/internal/modules/users/domain/email_test.go`, `backend/internal/modules/auth/domain/password_test.go`, `backend/internal/modules/auth/application/service_test.go` (integración, con adaptadores reales de `users` y `organizations` conectados en la prueba)

**Interfaces:**
- Produces:
  - `users/domain.NormalizeEmail(s string) (string, error)`: recorta y pasa a minúsculas. Exige una sola `@`, parte local no vacía, dominio con al menos un `.` y longitud ≤ 254; si no, `user.email_invalid`.
  - `users/domain.User{ID uuid.UUID; Email, Name, PasswordHash string; CreatedAt time.Time}`
  - `users/application.Service`, con `Create(ctx, email, name, passwordHash string) (domain.User, error)` (correo duplicado → `user.email_taken`, 409), `GetByEmail(ctx, email) (domain.User, error)`, `GetByID(ctx, id uuid.UUID) (domain.User, error)` y `SetPasswordHash(ctx, id uuid.UUID, hash string) error`
  - `auth/domain.ValidatePassword(p string) error`: `auth.password_too_short` si tiene menos de 8 runas, `auth.password_too_long` si tiene más de 128
  - `auth/application` (puertos definidos aquí y conectados en `cmd/api`):
    - `type UserPort interface{ Create(ctx, email, name, hash string) (UserRef, error); GetByEmail(ctx, email string) (UserRef, error); GetByID(ctx, id uuid.UUID) (UserRef, error); SetPasswordHash(ctx, id uuid.UUID, hash string) error }`, con `UserRef{ID uuid.UUID; Email, Name, PasswordHash string}`
    - `type OrganizationPort interface{ Create(ctx, id uuid.UUID, name, businessType string, owner uuid.UUID) error; MembershipsOfUser(ctx, userID uuid.UUID) ([]MembershipRef, error) }`, con `MembershipRef{OrganizationID uuid.UUID; Role string}`
    - `type Hasher interface{ Hash(p string) (string, error); Verify(p, hash string) (bool, error) }`
  - `auth/application.NewService(deps Deps) *Service`, con `Deps{Users UserPort; Orgs OrganizationPort; Hasher Hasher; Sessions SessionStore; Attempts AttemptStore; Resets ResetStore; Mailer notifications.Mailer; Tx tx.Runner; Now func() time.Time; SessionTTL time.Duration; PublicOrigin string}`
  - `(*Service) SignUp(ctx, SignUpInput{BusinessName, BusinessType, OwnerName, Email, Password string}) (Session, error)`: genera el `orgID`; dentro de `InOrgTx(orgID)` crea el usuario, la organización, la membresía y la sesión
  - `(*Service) Login(ctx, email, password string) (Session, error)`
  - `(*Service) Logout(ctx, rawToken string) error`
  - `(*Service) Authenticate(ctx, rawToken string) (authctx.Principal, error)`
  - `(*Service) RequestPasswordReset(ctx, email string) error`
  - `(*Service) ResetPassword(ctx, rawToken, newPassword string) error`
  - `Session{RawToken string; ExpiresAt time.Time; Principal authctx.Principal}`
  - **Token de sesión:** 32 bytes aleatorios en base64url. En la base se guarda solo su SHA-256.
  - **Límite de intentos:** 5 fallos por correo en 15 min → `auth.too_many_attempts` (429), aunque la contraseña sea correcta.
  - **Errores de credenciales:** correo inexistente y contraseña incorrecta devuelven el mismo error, `auth.invalid_credentials` (401).
  - **Sesión vencida o desconocida:** `auth.required` (401).
  - **Recuperación:** token de un solo uso válido 1 h. Al usarlo se cierran todas las sesiones del usuario. Si el correo no existe, `RequestPasswordReset` devuelve `nil` y no envía nada.
  - **Correo:** `notifications.Mailer interface{ Send(ctx context.Context, to, subject, textBody string) error }`, con implementación SMTP (Mailpit en local). El enlace es `{PublicOrigin}/restablecer?token=…`.
- Migración:
  - `users` (global, `unique(lower(email))`)
  - `sessions(token_hash bytea pk, user_id, organization_id, expires_at, created_at)`
  - `login_attempts(email, attempted_at)`
  - `password_resets(token_hash pk, user_id, expires_at, used_at)`
  - Son tablas globales sin RLS: solo las toca su módulo.

- [ ] **Step 1: Write the failing tests**

```go
func TestNormalizeEmail(t *testing.T) {
	if got, err := domain.NormalizeEmail("  Ana@Mail.COM "); err != nil || got != "ana@mail.com" { t.Fatalf("%q %v", got, err) }
	for _, bad := range []string{"", "ana", "ana@", "@mail.com", "a@b", "a@@b.com", strings.Repeat("a", 250) + "@x.pe"} {
		if _, err := domain.NormalizeEmail(bad); err == nil { t.Errorf("%q aceptado", bad) }
	}
}

func TestValidatePassword(t *testing.T) {
	codeOf := func(err error) string { var ae *apperr.Error; if errors.As(err, &ae) { return ae.Code }; return "" }
	if codeOf(domain.ValidatePassword("1234567")) != "auth.password_too_short" { t.Fatal("7 runas") }
	if codeOf(domain.ValidatePassword(strings.Repeat("ñ", 129))) != "auth.password_too_long" { t.Fatal("129 runas") }
	if domain.ValidatePassword("ñandú2026") != nil { t.Fatal("válida rechazada") }
}

func TestSignUp_CreatesEverythingAndAuthenticates(t *testing.T) {
	// s.SignUp(... Email:"Ana@Mail.com", BusinessType:"zapateria") → sess
	// p, _ := s.Authenticate(ctx, sess.RawToken) → p.Role == "owner" && p.OrganizationID == sess.Principal.OrganizationID
	// select count(*) from sessions where token_hash = sha256(raw) == 1 y nunca existe una fila con el token en claro
}
func TestSignUp_DuplicateEmailIsConflictAndLeavesNoOrphan(t *testing.T) {
	// 1.º SignUp con "ana@mail.com"; 2.º con " ANA@mail.com" → código "auth.email_taken" (409);
	// select count(*) from organizations (con el rol dueño) == 1
}
func TestLogin_UnknownEmailAndWrongPasswordSameError(t *testing.T) {
	// ambos → código "auth.invalid_credentials"
}
func TestLogin_RateLimitedAfterFiveFailures(t *testing.T) {
	// 5 Login con contraseña mala; el 6.º con la correcta → "auth.too_many_attempts"; reloj +15 min → OK
}
func TestAuthenticate_ExpiredSessionIsUnauthorized(t *testing.T) {
	// reloj + SessionTTL + 1 s → código "auth.required"
}
func TestLogout_InvalidatesSession(t *testing.T) {
	// Logout(raw) → Authenticate(raw) da "auth.required"
}
func TestPasswordReset_SingleUseAndRevokesSessions(t *testing.T) {
	// RequestPasswordReset → el Mailer falso recibe 1 correo con un token en el enlace;
	// ResetPassword(token, "nueva-clave-1") → OK; la sesión anterior da "auth.required";
	// un 2.º ResetPassword(token, ...) → código "auth.reset_invalid"; Login con la nueva clave → OK
}
func TestRequestPasswordReset_UnknownEmailSendsNothing(t *testing.T) {
	// → err == nil y el Mailer falso tiene 0 correos
}
```

- [ ] **Step 2: Run test to verify it fails** — `cd backend && go test ./internal/modules/users/... ./internal/modules/auth/... -v` → FAIL.
- [ ] **Step 3: Implementar.** argon2id con `time=2, memory=64 MiB, threads=2, keyLen=32`, en formato PHC (`$argon2id$v=19$m=65536,t=2,p=2$…`).
- [ ] **Step 4: Run tests** — `make ci` → PASS.
- [ ] **Step 5: Commit** — `git commit -m "feat(auth,users): registro, ingreso, sesiones y recuperación de contraseña"`

### Task 13: `auth`: HTTP, middlewares y composición en `cmd/api`

**Files:**
- Create: `backend/internal/modules/auth/delivery/http.go`, `backend/internal/modules/auth/delivery/middleware.go`, `backend/cmd/api/wiring.go` (adaptadores de puertos `auth → users/organizations`)
- Modify: `backend/cmd/api/main.go`
- Test: `backend/internal/modules/auth/delivery/http_test.go`, `backend/cmd/api/wiring_test.go`

**Interfaces:**
- Consumes: `auth/application.Service` (Tarea 12), `organizations/delivery.Register` (Tarea 11)
- Produces:
  - `delivery.Register(srv *httpserver.Server, s *application.Service, cfg CookieConfig)`, con `CookieConfig{Secure bool; TTL time.Duration}`
  - `delivery.RequireSession(s *application.Service) func(http.Handler) http.Handler`: lee `wacrm_session`, llama a `Authenticate` y coloca el `authctx.Principal`; si falla, 401 `auth.required`
  - `delivery.RequireSameOrigin(publicOrigin string) func(http.Handler) http.Handler`: en POST/PUT/PATCH/DELETE exige que `Origin` sea igual a `publicOrigin` y que `Content-Type` empiece por `application/json`; si no, 403 `auth.bad_origin` o 415 `request.unsupported_media_type`
  - **Rutas:**
    - `POST /api/auth/signup` → 201 + cookie; body `{"user":{"id","name","email"},"organization":{"id","name","business_type"}}`
    - `POST /api/auth/login` → 200 + cookie (mismo body)
    - `POST /api/auth/logout` → 204; borra la cookie con `Max-Age=0`
    - `GET /api/auth/me` → 200 (mismo body) o 401
    - `POST /api/auth/password-reset/request` → 202 siempre
    - `POST /api/auth/password-reset/confirm` → 204
  - `cmd/api` compone `users`, `organizations` y `auth`, aplica `RequireSameOrigin` a todo `/api/` y `RequireSession` a todo salvo `signup`, `login` y `password-reset/*`

- [ ] **Step 1: Write the failing tests**

```go
func TestSignupEndpoint_SetsSecureSessionCookie(t *testing.T) {
	// POST /api/auth/signup con Origin = PublicOrigin, JSON válido → 201;
	// cookie "wacrm_session": HttpOnly, SameSite=Lax, Path "/", MaxAge == 2592000; body.organization.business_type == "zapateria"
}
func TestMutatingRequest_WithForeignOrigin_IsForbidden(t *testing.T) {
	// Origin "https://evil.example" → 403 "auth.bad_origin"; sin Origin → 403 "auth.bad_origin"
}
func TestMutatingRequest_FormEncoded_Is415(t *testing.T) {
	// Content-Type application/x-www-form-urlencoded → 415 "request.unsupported_media_type"
}
func TestMe_WithExpiredOrUnknownCookie_Is401(t *testing.T) {
	// cookie inventada → 401 "auth.required"; cookie vencida (reloj +TTL) → 401
}
func TestLogout_ClearsCookieAndSession(t *testing.T) {
	// logout → Set-Cookie con MaxAge < 0; /me con la cookie anterior → 401
}
func TestWiring_SignupThenGetOrganization(t *testing.T) {
	// router completo de cmd/api sobre testkit: signup → GET /api/organization con la cookie → 200, timezone "America/Lima"
}
```

- [ ] **Step 2: Run test to verify it fails** — `cd backend && go test ./internal/modules/auth/delivery/ ./cmd/api/ -v` → FAIL.
- [ ] **Step 3: Implementar.**
- [ ] **Step 4: Run tests** — `make ci` → PASS.
- [ ] **Step 5: Commit** — `git commit -m "feat(auth): API de sesión, middlewares de sesión y origen, composición en cmd/api"`

### Task 14: Contrato OpenAPI

**Files:**
- Create: `backend/api/openapi.yaml` (OpenAPI 3.1, con todas las rutas de las Tareas 2, 11 y 13, sus esquemas y errores)
- Test: `backend/cmd/api/contract_test.go`

**Interfaces:**
- Consumes: `(*httpserver.Server) Routes()` (Tarea 2)

- [ ] **Step 1: Write the failing test**

```go
func TestRoutesMatchOpenAPI(t *testing.T) {
	spec := loadSpecOperations(t, "../../api/openapi.yaml") // []string{"GET /healthz", "POST /api/auth/signup", ...} vía yaml.v3
	srv := buildServer(t)                                   // misma función que usa main con dependencias de prueba
	got, want := sorted(srv.Routes()), sorted(spec)
	if !slices.Equal(got, want) {
		t.Fatalf("rutas sin documentar o documentadas sin ruta:\nrouter=%v\nspec=%v", got, want)
	}
}
```

- [ ] **Step 2: Run** → FAIL (falta el archivo). **Step 3:** escribir `openapi.yaml`. **Step 4:** `make ci` → PASS (agregar el objetivo `contract`, que corre esta prueba, a `ci`).
- [ ] **Step 5: Commit** — `git commit -m "docs(api): contrato OpenAPI verificado contra el router"`

### Task 15: Pruebas adversariales y PR del Hito B

Igual que la Tarea 9, con estos valores:
- `{SECCIONES_DEL_DISEÑO}`: §6.2 (registro), §7.2, §7.4 y §7.7.
- `{TAREAS_DEL_PLAN}`: Tareas 10 a 14.
- `{FEATURE}`: `fase0-cuentas`.

Ataques mínimos:
- Correos con Unicode o espacios internos.
- Contraseñas de 128 emojis.
- Registro concurrente con el mismo correo (20 goroutines → exactamente 1 éxito).
- Cookie de sesión de otro usuario manipulada.
- Horarios con `24:01` o `-1`.
- Cuerpo de 2 MiB.
- `Origin` con mayúsculas o una barra final.

Después: push y PR `feature/fase0-cuentas` → `dev`.

---

## Hito C: `feature/fase0-frontend-base` (worktree `.worktrees/fase0-frontend-base`)

### Task 16: Identidad visual con `frontend-design`

**Files:**
- Create: `docs/design/identidad-visual.md`, `frontend/app/src/styles/theme.css`, `frontend/app/src/styles/contrast.ts`
- Test: `frontend/app/src/styles/contrast.test.ts`

**Interfaces:**
- Produces:
  - Tokens en `@theme` de Tailwind v4: colores, tipografías, escala y radios.
  - `contrastPairs: Array<{ name: string; fg: string; bg: string }>`, con los pares texto/fondo que usa la app, en hex.
  - `contrastRatio(fg: string, bg: string): number` (WCAG 2.x).

- [ ] **Step 1: Invocar el skill `frontend-design`** con este brief:
  - Producto: CRM para dueños de bodegas, zapaterías y sastrerías de barrio en Perú. Se usa todo el día en el celular y también en PC.
  - Tareas principales: contestar, dar seguimiento, mover ventas.
  - Debe sentirse cercano y local, no "SaaS genérico".
  - Seguir su proceso: plan de tokens → revisión contra el brief → construcción.
  - Registrar paleta, tipografías, escala, alineación, principios y lo que se descartó (y por qué) en `docs/design/identidad-visual.md`.
- [ ] **Step 2: Write the failing test**

```ts
import { contrastPairs, contrastRatio } from './contrast'
test.each(contrastPairs)('$name cumple AA (≥ 4.5)', ({ fg, bg }) => {
  expect(contrastRatio(fg, bg)).toBeGreaterThanOrEqual(4.5)
})
test('calcula negro sobre blanco = 21', () => {
  expect(contrastRatio('#000000', '#ffffff')).toBeCloseTo(21, 1)
})
```

- [ ] **Step 3: Run** — `cd frontend && npm test -w app -- contrast` → FAIL.
- [ ] **Step 4: Implementar** `contrast.ts` y `theme.css` con los valores del documento.
- [ ] **Step 5: Run** → PASS. **Commit** — `git commit -m "feat(app): identidad visual y tokens con contraste AA verificado"`

> Nota de orden: el scaffold de Vite (Tarea 17, paso 1) se hace antes del paso 2 de esta tarea si `frontend/app` aún no existe. Las dos tareas comparten la rama.

### Task 17: App: scaffold, PWA y navegación

**Files:**
- Create:
  - `frontend/package.json` (npm workspaces: `app`)
  - `frontend/app/{package.json,vite.config.ts,tsconfig.json,index.html,eslint.config.js}`
  - `frontend/app/src/{main.tsx,router.tsx}`
  - `frontend/app/src/shell/{AppShell.tsx,NavItems.ts}`
  - `frontend/app/src/pages/{HoyPage.tsx,ChatsPage.tsx,ClientesPage.tsx,MasPage.tsx}`
  - `frontend/app/public/{manifest icons}`
- Test: `frontend/app/src/shell/AppShell.test.tsx`

**Interfaces:**
- Produces:
  - `NAV_ITEMS = [{ to: '/hoy', label: 'Hoy' }, { to: '/chats', label: 'Chats' }, { to: '/clientes', label: 'Clientes' }, { to: '/mas', label: 'Más' }]`
  - `<AppShell>`: un único `<nav aria-label="Principal">`, barra inferior por debajo de 1024 px y menú lateral desde 1024 px (solo CSS, `lg:`); el contenido va en `<main>`
  - **Rutas:** `/` redirige a `/hoy`
  - **Estados vacíos** en español de Perú:
    - Hoy: "Aquí verás a quién contestar y a quién dar seguimiento."
    - Chats: "Cuando conectes tu WhatsApp, tus conversaciones aparecerán aquí."
    - Clientes: "Cada persona que te escriba se convertirá en un cliente."
  - **PWA:** `vite-plugin-pwa` con `name` y `short_name` según la identidad, `display: standalone`, `lang: es-PE`, íconos de 192 y 512 px
  - **Dev server:** proxy `/api` → `http://localhost:8080`

- [ ] **Step 1: Scaffold** — Vite + React + TS, Tailwind v4, React Router, TanStack Query, Vitest + Testing Library, ESLint y `vite-plugin-pwa`. Scripts: `dev`, `build`, `preview`, `test`, `lint`, `typecheck`.
- [ ] **Step 2: Write the failing test**

```tsx
test('muestra las 4 secciones con su ruta y marca la actual', () => {
  render(<MemoryRouter initialEntries={['/chats']}><AppShell><p>x</p></AppShell></MemoryRouter>)
  const nav = screen.getByRole('navigation', { name: 'Principal' })
  const links = within(nav).getAllByRole('link')
  expect(links.map(l => [l.textContent, l.getAttribute('href')])).toEqual([
    ['Hoy', '/hoy'], ['Chats', '/chats'], ['Clientes', '/clientes'], ['Más', '/mas'],
  ])
  expect(within(nav).getByRole('link', { name: 'Chats' })).toHaveAttribute('aria-current', 'page')
  expect(screen.getByRole('main')).toHaveTextContent('x')
})
```

- [ ] **Step 3: Run** — `cd frontend && npm test -w app` → FAIL. **Step 4: Implementar** con `frontend-design` y los tokens de la Tarea 16. **Step 5: Run** → PASS.
- [ ] **Step 6: Agregar `test-frontend`** a `Makefile` (`cd frontend && npm ci && npm run lint -w app && npm run typecheck -w app && npm test -w app -- --run`) e incluirlo en `ci`. `make ci` → PASS.
- [ ] **Step 7: Commit** — `git commit -m "feat(app): PWA con navegación Hoy/Chats/Clientes/Más"`

### Task 18: Registro, ingreso y sesión en la app

**Files:**
- Create:
  - `frontend/app/src/api/client.ts`
  - `frontend/app/src/auth/{RegisterPage.tsx,LoginPage.tsx,RequireAuth.tsx,useSession.ts,messages.ts}`
  - `frontend/app/src/test/msw.ts`
- Test: `frontend/app/src/auth/RegisterPage.test.tsx`, `LoginPage.test.tsx`, `RequireAuth.test.tsx`

**Interfaces:**
- Consumes: la API de la Tarea 13.
- Produces:
  - `api<T>(path: string, init?: RequestInit): Promise<T>`: `credentials: 'include'` y JSON. Si la respuesta no es 2xx, lanza `ApiError { status: number; code: string; message: string }`.
  - `messages: Record<string, string>`:
    - `auth.invalid_credentials`: "Correo o contraseña incorrectos."
    - `auth.email_taken`: "Ya existe una cuenta con ese correo."
    - `auth.too_many_attempts`: "Demasiados intentos. Espera 15 minutos e intenta de nuevo."
    - `auth.password_too_short`: "La contraseña debe tener al menos 8 caracteres."
    - `user.email_invalid`: "Revisa tu correo."
    - `organization.name_invalid`: "El nombre del negocio debe tener entre 2 y 80 caracteres."
    - `internal`: "Ocurrió un error inesperado. Intenta de nuevo."
  - **Rutas públicas:**
    - `/registro`: campos "Nombre de tu negocio", "Giro" (Zapatería, Sastrería, Bodega, Tienda, Otro), "Tu nombre", "Correo" y "Contraseña"; botón "Crear cuenta gratis"
    - `/ingresar`: campos "Correo" y "Contraseña"; botón "Ingresar"
  - `<RequireAuth>`: consulta `/api/auth/me`; si recibe 401, redirige a `/ingresar`
  - **Cerrar sesión:** botón "Cerrar sesión" en Más
  - **Saludo en Hoy:** "Hola, {nombre}" y el nombre del negocio

- [ ] **Step 1: Write the failing tests**

```tsx
test('registro: valida vacíos en el cliente', async () => {
  renderAt('/registro'); await userEvent.click(screen.getByRole('button', { name: 'Crear cuenta gratis' }))
  expect(await screen.findByText('Ingresa el nombre de tu negocio')).toBeInTheDocument()
})
test('registro: muestra el mensaje del código 409', async () => {
  server.use(http.post('/api/auth/signup', () => HttpResponse.json({ error: { code: 'auth.email_taken', message: 'x' } }, { status: 409 })))
  renderAt('/registro'); await fillRegister(); await submit()
  expect(await screen.findByText('Ya existe una cuenta con ese correo.')).toBeInTheDocument()
})
test('registro exitoso lleva a /hoy', async () => { /* 201 → location.pathname === '/hoy' */ })
test('ingreso: 401 y 429 muestran sus mensajes', async () => { /* textos exactos de messages */ })
test('RequireAuth: 401 en /me redirige a /ingresar', async () => { /* renderAt('/hoy') → '/ingresar' */ })
```

- [ ] **Step 2: Run** → FAIL. **Step 3: Implementar** (con `frontend-design`). **Step 4:** `make ci` → PASS.
- [ ] **Step 5: Commit** — `git commit -m "feat(app): registro, ingreso, sesión y cierre de sesión"`

### Task 19: Extremo a extremo en celular, tablet y PC

**Files:**
- Create: `frontend/app/playwright.config.ts`, `frontend/app/e2e/registro.spec.ts`, `frontend/app/e2e/sesion.spec.ts`, `scripts/e2e.sh`
- Modify: `Makefile` (objetivo `e2e`, incluido en `ci`)

**Interfaces:**
- Consumes: `docker-compose.yml` (db, mailpit), `cmd/migrate` y `cmd/api` (con `COOKIE_SECURE=false` y `PUBLIC_ORIGIN=http://localhost:4173`), y `vite preview` en el puerto 4173 con proxy `/api`.
- Proyectos de Playwright:
  - `celular`: 390×844, `isMobile`, `hasTouch`
  - `tablet`: 820×1180
  - `pc`: 1440×900

- [ ] **Step 1: Write the failing tests**

```ts
test('registro lleva a Hoy y la navegación se adapta al tamaño', async ({ page }, info) => {
  const email = `e2e+${Date.now()}-${info.project.name}@example.com`
  await page.goto('/registro')
  await page.getByLabel('Nombre de tu negocio').fill('Zapatería Lupita')
  await page.getByLabel('Giro').selectOption({ label: 'Zapatería' })
  await page.getByLabel('Tu nombre').fill('Lupita')
  await page.getByLabel('Correo').fill(email)
  await page.getByLabel('Contraseña').fill('ñandú-2026')
  await page.getByRole('button', { name: 'Crear cuenta gratis' }).click()
  await expect(page).toHaveURL(/\/hoy$/)
  await expect(page.getByText('Zapatería Lupita')).toBeVisible()
  const box = (await page.getByRole('navigation', { name: 'Principal' }).boundingBox())!
  const vp = page.viewportSize()!
  if (info.project.name === 'pc') expect(box.x + box.width).toBeLessThan(320)   // menú lateral
  else expect(box.y).toBeGreaterThan(vp.height * 0.8)                           // barra inferior
})

test('cerrar sesión protege Hoy y volver a ingresar funciona', async ({ page }) => {
  // registrar → Más → "Cerrar sesión" → URL /ingresar; goto('/hoy') → /ingresar; ingresar → /hoy
})
```

- [ ] **Step 2: Run** — `make e2e` → FAIL.
- [ ] **Step 3: Implementar `scripts/e2e.sh`:** levanta `db` y `mailpit`, migra, arranca la api en segundo plano, hace `build` y `preview` del frontend, corre `npx playwright test` y apaga todo con un `trap`.
- [ ] **Step 4: Run** — `make e2e` → PASS en los 3 proyectos. `make ci` → PASS.
- [ ] **Step 5: Commit** — `git commit -m "test(e2e): registro y sesión en celular, tablet y PC"`

### Task 20: Pruebas adversariales y PR del Hito C

Igual que la Tarea 9, con estos valores:
- `{SECCIONES_DEL_DISEÑO}`: §6.6 y §8.7.
- `{TAREAS_DEL_PLAN}`: Tareas 16 a 19.
- `{FEATURE}`: `fase0-frontend-base`.

Ataques mínimos:
- Nombres de negocio de 80 emojis (¿se rompe la barra?).
- Pantalla de 320 px de ancho.
- Zoom de texto al 200 %.
- Navegación solo con teclado (foco visible).
- Doble clic en "Crear cuenta gratis" (¿se crean dos registros?).
- Volver atrás tras cerrar sesión.
- Sin red al enviar el formulario.

Las pruebas adversariales van en `frontend/app/tests/adversarial/fase0-frontend-base/` (Vitest o Playwright). Después: push y PR → `dev`.

---

## Hito D: `feature/fase0-entrega` (worktree `.worktrees/fase0-entrega`)

### Task 21: Contenedores, `receptor` y compose completo

**Files:**
- Create:
  - `backend/cmd/receptor/main.go` (por ahora solo `GET /healthz` en `RECEPTOR_ADDR`)
  - `backend/Dockerfile` (multi-stage; imagen final distroless con `/app/api`, `/app/receptor`, `/app/workers` y `/app/migrate`)
  - `backend/.dockerignore`
  - `frontend/app/Dockerfile` (build + nginx con proxy `/api`)
  - `scripts/smoke.sh`
- Modify: `docker-compose.yml` (perfil `full` con `migrate`, `api`, `receptor`, `workers` y `app`) y `Makefile` (`docker-build` y `smoke`, incluidos en `ci`)
- Test: `backend/cmd/receptor/main_test.go`, `scripts/smoke.sh`

**Interfaces:**
- Produces: `make smoke` levanta el perfil `full` y verifica:
  - `curl -fsS localhost:8080/healthz`, `:8081/healthz` y `:8082/healthz` → `{"status":"ok"}`
  - `curl -fsS localhost:8088/` → 200 y contiene `<div id="root">`
  - Al terminar, apaga todo.

- [ ] **Step 1: Write the failing test** — `TestReceptorHealthz_ReturnsOK`, igual a la de la Tarea 2 pero sobre el servidor del receptor. `scripts/smoke.sh` termina con `exit 1` si algún `curl` falla.
- [ ] **Step 2: Run** — `make smoke` → FAIL (no existen las imágenes).
- [ ] **Step 3: Implementar.**
- [ ] **Step 4: Run** — `make docker-build smoke` y `make ci` → PASS.
- [ ] **Step 5: Commit** — `git commit -m "build: imágenes de contenedor, receptor y prueba de humo"`

### Task 22: GitHub Actions y protección de ramas

**Files:**
- Create: `.github/workflows/ci.yml`, `docs/process/proteccion-de-ramas.md`

**Interfaces:**
- Produces: un workflow `ci` que se dispara con `pull_request` (hacia `dev` y `main`) y con `push` (a `dev` y `main`). Jobs:
  - `backend`: setup-go 1.27, golangci-lint, `make fmt-check vet lint arch test-integration contract`
  - `frontend`: setup-node 26, `make test-frontend`
  - `e2e`: depende de los dos anteriores; `npx playwright install --with-deps` y `make e2e`
  - `docker`: `make docker-build smoke`
- Los jobs ejecutan los mismos objetivos que `make ci`, así que el resultado local y el remoto son el mismo.

- [ ] **Step 1: Escribir `ci.yml`** y validarlo localmente: `make ci` → PASS.
- [ ] **Step 2: Escribir `proteccion-de-ramas.md`** con el comando que protege `main` y `dev`:
  - PR obligatorio.
  - Checks `backend`, `frontend`, `e2e` y `docker` en verde.
  - Sin push directo.
  - Sin force-push.

  Comando: `gh api -X PUT repos/ARamosA0/WP_CRM/branches/<rama>/protection …`, con el cuerpo JSON completo.
- [ ] **Step 3: Aplicar la protección: requiere que el dueño del producto inicie sesión con `gh auth login` y lo autorice.** No se ejecuta sin su confirmación.
- [ ] **Step 4: Commit** — `git commit -m "ci: GitHub Actions con el mismo pipeline de make ci"`

### Task 23: Pruebas adversariales, PR del Hito D y QA de la Fase 0

- [ ] **Step 1:** Seguir la Tarea 9 con estos valores:
  - `{SECCIONES_DEL_DISEÑO}`: §7.1, §7.8 y §8.3.
  - `{TAREAS_DEL_PLAN}`: Tareas 21 y 22.
  - `{FEATURE}`: `fase0-entrega`.

  Ataques mínimos:
  - Contenedor `workers` recibe SIGTERM con entregas en curso.
  - La base de datos se cae y vuelve (los procesos se recuperan sin reiniciarse).
  - Variables de entorno faltantes (los procesos fallan al arrancar con un mensaje claro).
- [ ] **Step 2:** Push y PR → `dev`. Verificar que **GitHub Actions queda en verde** en el PR: `gh pr checks --watch`.
- [ ] **Step 3: QA manual de la Fase 0** (local, con `make smoke` levantado), en Chrome móvil o emulador, en tablet y en PC:
  - [ ] Registro con giro "Bodega" → Hoy muestra el nombre del negocio.
  - [ ] Cerrar sesión → `/hoy` redirige a `/ingresar`.
  - [ ] Ingreso con mayúsculas en el correo funciona.
  - [ ] 6 intentos fallidos → mensaje de espera.
  - [ ] Recuperación de contraseña: el correo llega a Mailpit (`localhost:8025`), el enlace funciona y solo sirve una vez.
  - [ ] La app se puede instalar (PWA) en Android y aparece con su nombre e ícono.
  - [ ] En PC, menú lateral. En celular y tablet, barra inferior.
- [ ] **Step 4:** Reportar al dueño del producto el resultado de la QA y pedirle la decisión de hosting para staging (diseño §10.4) antes de escribir el plan de la Fase 1.
