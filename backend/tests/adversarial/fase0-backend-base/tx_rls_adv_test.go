package adversarial_test

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/ARamosA0/WP_CRM/backend/internal/platform/database"
	"github.com/ARamosA0/WP_CRM/backend/tests/testkit"
)

func probe(t *testing.T, db *testkit.DB) {
	t.Helper()
	for _, q := range []string{
		`create table rls_probe(id uuid primary key, organization_id uuid not null, note text)`,
		`select app_enable_tenant_rls('rls_probe')`,
	} {
		if _, err := db.Owner.Exec(t.Context(), q); err != nil {
			t.Fatal(err)
		}
	}
}

func seedOrgs(t *testing.T, m *database.TxManager, orgs ...uuid.UUID) {
	t.Helper()
	for _, org := range orgs {
		err := m.InOrgTx(t.Context(), org, func(ctx context.Context) error {
			_, err := m.Q(ctx).Exec(ctx, `insert into rls_probe values ($1,$2,'🙂 ñ')`, uuid.New(), org)
			return err
		})
		if err != nil {
			t.Fatal(err)
		}
	}
}

func countIn(t *testing.T, m *database.TxManager, org uuid.UUID) int {
	t.Helper()
	var n int
	run := func(ctx context.Context) error {
		return m.Q(ctx).QueryRow(ctx, `select count(*) from rls_probe`).Scan(&n)
	}
	var err error
	if org == uuid.Nil {
		err = m.InTx(t.Context(), run)
	} else {
		err = m.InOrgTx(t.Context(), org, run)
	}
	if err != nil {
		t.Fatal(err)
	}
	return n
}

// Ataque obligatorio: InOrgTx con uuid.Nil (también anidado) → error y fn no
// corre; nunca una transacción "sin filtro".
func TestAdv_InOrgTx_NilOrg(t *testing.T) {
	t.Parallel()
	db := testkit.NewPostgres(t)
	probe(t, db)
	m := database.NewTxManager(db.App)
	a := uuid.New()
	seedOrgs(t, m, a, uuid.New())

	ran := false
	err := m.InOrgTx(t.Context(), uuid.Nil, func(context.Context) error { ran = true; return nil })
	if !errors.Is(err, database.ErrNoOrganization) || ran {
		t.Fatalf("InOrgTx(Nil) = %v, fn corrió = %v", err, ran)
	}
	ran = false
	err = m.InOrgTx(t.Context(), a, func(ctx context.Context) error {
		return m.InOrgTx(ctx, uuid.Nil, func(context.Context) error { ran = true; return nil })
	})
	if err == nil || ran {
		t.Fatalf("InOrgTx(Nil) anidado = %v, fn corrió = %v", err, ran)
	}
	ran = false
	err = m.InTx(t.Context(), func(ctx context.Context) error {
		return m.InOrgTx(ctx, a, func(context.Context) error { ran = true; return nil })
	})
	if err == nil || ran {
		t.Fatalf("InOrgTx(a) dentro de InTx = %v, fn corrió = %v (escalada de sin-negocio a negocio)", err, ran)
	}
}

// RLS: UPDATE que mueve una fila a otro negocio, DELETE/UPDATE de filas
// ajenas y TRUNCATE (que se salta RLS) deben fallar o no afectar nada.
func TestAdv_RLS_CrossTenantWrites(t *testing.T) {
	t.Parallel()
	db := testkit.NewPostgres(t)
	probe(t, db)
	m := database.NewTxManager(db.App)
	a, b := uuid.New(), uuid.New()
	seedOrgs(t, m, a, b)

	err := m.InOrgTx(t.Context(), a, func(ctx context.Context) error {
		_, err := m.Q(ctx).Exec(ctx, `update rls_probe set organization_id = $1`, b)
		return err
	})
	if err == nil || !strings.Contains(err.Error(), "row-level security") {
		t.Fatalf("mover fila de a a b = %v, want violación de RLS", err)
	}
	var affected int64
	err = m.InOrgTx(t.Context(), a, func(ctx context.Context) error {
		tag, err := m.Q(ctx).Exec(ctx, `delete from rls_probe where organization_id = $1`, b)
		affected = tag.RowsAffected()
		return err
	})
	if err != nil || affected != 0 {
		t.Fatalf("delete de filas de b desde a: err=%v filas=%d", err, affected)
	}
	err = m.InOrgTx(t.Context(), a, func(ctx context.Context) error {
		_, err := m.Q(ctx).Exec(ctx, `truncate rls_probe`)
		return err
	})
	if err == nil {
		t.Fatal("TRUNCATE (se salta RLS) permitido al rol de la app")
	}
	if countIn(t, m, b) != 1 {
		t.Fatal("la fila de b desapareció")
	}
}

// RLS: el rol de la app no puede desactivar RLS, crear políticas, crear
// tablas/funciones ni escalar rol.
func TestAdv_RLS_AppRoleCannotTamper(t *testing.T) {
	t.Parallel()
	db := testkit.NewPostgres(t)
	probe(t, db)
	for _, q := range []string{
		`alter table rls_probe disable row level security`,
		`alter table rls_probe no force row level security`,
		`drop policy tenant_isolation on rls_probe`,
		`create policy everyone on rls_probe using (true)`,
		`select app_enable_tenant_rls('rls_probe')`,
		`set role postgres`,
		`alter role app_user bypassrls`,
		`create table evil(x int)`,
		`create function evil() returns int language sql security definer as 'select 1'`,
		`drop table outbox_events`,
		`alter table outbox_events add column x int`,
	} {
		if _, err := db.App.Exec(t.Context(), q); err == nil {
			t.Errorf("el rol de la app pudo ejecutar: %s", q)
		}
	}
}

// RLS: un valor de sesión basura en app.organization_id (no UUID) nunca
// muestra filas; InOrgTx/InTx lo sobrescriben.
func TestAdv_RLS_GarbageSessionSetting(t *testing.T) {
	t.Parallel()
	db := testkit.NewPostgres(t)
	probe(t, db)
	sep := "?"
	if strings.Contains(db.AppURL, "?") {
		sep = "&"
	}
	pool, err := pgxpool.New(t.Context(), db.AppURL+sep+"pool_max_conns=1")
	if err != nil {
		t.Fatal(err)
	}
	defer pool.Close()
	m := database.NewTxManager(pool)
	a, b := uuid.New(), uuid.New()
	seedOrgs(t, m, a, b)

	for _, bad := range []string{"no-es-uuid", "' or 1=1 --", "😀", a.String() + "," + b.String()} {
		if _, err := pool.Exec(t.Context(), `select set_config('app.organization_id', $1, false)`, bad); err != nil {
			t.Fatal(err)
		}
		var n int
		if err := pool.QueryRow(t.Context(), `select count(*) from rls_probe`).Scan(&n); err == nil && n != 0 {
			t.Fatalf("con app.organization_id=%q de sesión se ven %d filas", bad, n)
		}
		if got := countIn(t, m, uuid.Nil); got != 0 {
			t.Fatalf("InTx tras valor de sesión %q ve %d filas", bad, got)
		}
		if got := countIn(t, m, a); got != 1 {
			t.Fatalf("InOrgTx(a) tras valor de sesión %q ve %d filas", bad, got)
		}
	}
}

// Concurrencia y pánicos: 30 pánicos dentro de InOrgTx con un pool de 10
// conexiones no fugan conexiones ni dejan filas.
func TestAdv_InOrgTx_PanicsDoNotLeakConnections(t *testing.T) {
	t.Parallel()
	db := testkit.NewPostgres(t)
	probe(t, db)
	m := database.NewTxManager(db.App)
	a := uuid.New()
	for range 30 {
		func() {
			defer func() { _ = recover() }()
			ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
			defer cancel()
			_ = m.InOrgTx(ctx, a, func(ctx context.Context) error {
				if _, err := m.Q(ctx).Exec(ctx, `insert into rls_probe values ($1,$2,'x')`, uuid.New(), a); err != nil {
					t.Error(err)
				}
				panic("boom")
			})
		}()
	}
	if n := countIn(t, m, a); n != 0 {
		t.Fatalf("filas tras pánicos = %d, want 0", n)
	}
	if st := db.App.Stat(); st.AcquiredConns() != 0 {
		t.Fatalf("conexiones retenidas tras pánicos = %d", st.AcquiredConns())
	}
}

// Unicode: textos con emojis y caracteres nulos en parámetros no se
// almacenan corruptos ni rompen la transacción en silencio.
func TestAdv_InOrgTx_UnicodeRoundTrip(t *testing.T) {
	t.Parallel()
	db := testkit.NewPostgres(t)
	probe(t, db)
	m := database.NewTxManager(db.App)
	a := uuid.New()
	note := "Ñandú \U0001F468\u200d\U0001F469\u200d\U0001F467 \u202e اختبار \U0001F1F5\U0001F1EA"
	id := uuid.New()
	var got string
	err := m.InOrgTx(t.Context(), a, func(ctx context.Context) error {
		if _, err := m.Q(ctx).Exec(ctx, `insert into rls_probe values ($1,$2,$3)`, id, a, note); err != nil {
			return err
		}
		return m.Q(ctx).QueryRow(ctx, `select note from rls_probe where id = $1`, id).Scan(&got)
	})
	if err != nil || got != note {
		t.Fatalf("err=%v got=%q", err, got)
	}
}
