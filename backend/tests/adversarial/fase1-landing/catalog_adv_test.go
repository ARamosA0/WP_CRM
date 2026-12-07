package adversarial_test

import (
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/jackc/pgx/v5"

	"github.com/ARamosA0/WP_CRM/backend/internal/modules/billing/infrastructure"
	"github.com/ARamosA0/WP_CRM/backend/internal/platform/database"
	"github.com/ARamosA0/WP_CRM/backend/tests/testkit"
)

// Sin Docker: el INSERT de 00013 y catalog/plans.json tienen los mismos
// planes, en el mismo orden (position 1, 2, 3…), campo por campo. La prueba
// del paquete billing compara contra la base; esta no necesita Docker, así
// que corre también en `go test -short`.
func TestAdv_Catalog_MigrationAndJSONAreTheSame_Static(t *testing.T) {
	c := readCatalog(t)
	rows := readMigrationPlans(t)
	if len(rows) != len(c.Plans) {
		t.Fatalf("la migración inserta %d planes y plans.json tiene %d", len(rows), len(c.Plans))
	}
	for i, r := range rows {
		if r.Position != i+1 {
			t.Errorf("fila %d (%s): position = %d, se esperaba %d", i, r.Code, r.Position, i+1)
		}
		if !reflect.DeepEqual(r.jsonPlan, c.Plans[i]) {
			t.Errorf("plan %d distinto:\n  migración: %+v\n  plans.json: %+v", i, r.jsonPlan, c.Plans[i])
		}
	}
}

// Los precios del dueño del producto (plan de la Fase 1, "Planes y precios").
func TestAdv_Catalog_HasTheOwnerPrices(t *testing.T) {
	c := readCatalog(t)
	if c.Currency != "PEN" {
		t.Errorf("moneda = %q", c.Currency)
	}
	type fila struct{ precio, usuarios, extra int }
	want := []fila{{0, 1, 10}, {30, 2, 5}, {60, 4, 5}, {90, 6, 5}}
	var got []fila
	for _, p := range c.Plans {
		got = append(got, fila{p.MonthlyPrice, p.IncludedUsers, p.ExtraUserPrice})
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("planes = %+v, el dueño decidió %+v", got, want)
	}
}

// plans.json no pasa por los CHECK de la base hasta que alguien actualiza la
// migración: aquí se le exige lo mismo, y un poco más (códigos únicos, nada
// vacío, precios que suben, agregados sin repetir).
func TestAdv_Catalog_JSONIsValid(t *testing.T) {
	c := readCatalog(t)
	codes := map[string]bool{}
	for i, p := range c.Plans {
		if p.Code == "" || strings.TrimSpace(p.Name) == "" {
			t.Errorf("plan %d sin código o sin nombre: %+v", i, p)
		}
		if codes[p.Code] {
			t.Errorf("código repetido %q", p.Code)
		}
		codes[p.Code] = true
		if p.MonthlyPrice < 0 || p.ExtraUserPrice < 0 || p.IncludedUsers < 1 {
			t.Errorf("plan %q con valores fuera de rango: %+v", p.Code, p)
		}
		if len(p.Adds) == 0 {
			t.Errorf("plan %q no agrega nada", p.Code)
		}
		seen := map[string]bool{}
		for _, a := range p.Adds {
			if strings.TrimSpace(a) == "" || seen[a] {
				t.Errorf("plan %q: agregado vacío o repetido %q", p.Code, a)
			}
			seen[a] = true
		}
		if i > 0 && p.MonthlyPrice <= c.Plans[i-1].MonthlyPrice {
			t.Errorf("plan %q no cuesta más que el anterior", p.Code)
		}
		if i > 0 && p.IncludedUsers < c.Plans[i-1].IncludedUsers {
			t.Errorf("plan %q incluye menos usuarios que el anterior", p.Code)
		}
	}
	if len(c.Plans) == 0 || c.Plans[0].MonthlyPrice != 0 {
		t.Errorf("el primer plan debe ser el gratis: la landing dice \"Crear cuenta gratis\"")
	}
}

// La migración 00013 no choca con otra del mismo número y tiene su Down.
func TestAdv_Catalog_MigrationNumberAndDown(t *testing.T) {
	entries := readDir(t, "backend/migrations")
	var n int
	for _, e := range entries {
		if strings.HasPrefix(e, "00013_") {
			n++
		}
	}
	if n != 1 {
		t.Errorf("hay %d migraciones 00013_*", n)
	}
	m := upDownR.FindStringSubmatch(readRepoFile(t, "backend/migrations/00013_billing_plans.sql"))
	if m == nil || !strings.Contains(m[2], "DROP TABLE billing_plans") {
		t.Errorf("00013 sin Down que borre billing_plans")
	}
}

// El rol de la aplicación (app_login, miembro de app_user) solo puede leer
// el catálogo: ni cambiarlo, ni borrarlo, ni alterarlo, ni bloquearlo, ni
// darse permisos. Y PUBLIC no tiene nada.
func TestAdv_Catalog_AppRoleOnlyReads(t *testing.T) {
	if testing.Short() {
		t.Skip("integración")
	}
	db := testkit.NewPostgres(t)
	ctx := t.Context()

	plans, err := infrastructure.NewPostgresCatalog(database.NewTxManager(db.App)).Plans(ctx)
	if err != nil || len(plans) != 4 {
		t.Fatalf("la app no lee el catálogo: %d planes, %v", len(plans), err)
	}

	for _, q := range []string{
		`UPDATE billing_plans SET monthly_price = 0 WHERE code = 'plan-90'`,
		`DELETE FROM billing_plans WHERE code = 'gratis'`,
		`INSERT INTO billing_plans VALUES ('x', 'X', 1, 1, 1, '{}', 99)`,
		`TRUNCATE billing_plans`,
		`DROP TABLE billing_plans`,
		`ALTER TABLE billing_plans ADD COLUMN pwn text`,
		`ALTER TABLE billing_plans DROP CONSTRAINT billing_plans_monthly_price_check`,
		`ALTER TABLE billing_plans RENAME TO billing_plans_old`,
		`ALTER TABLE billing_plans OWNER TO app_user`,
		`CREATE INDEX pwn ON billing_plans (name)`,
		`COMMENT ON TABLE billing_plans IS 'pwn'`,
		`LOCK TABLE billing_plans IN ACCESS EXCLUSIVE MODE`,
		`SELECT * FROM billing_plans FOR UPDATE`,
		`CREATE TABLE billing_plans_x AS SELECT * FROM billing_plans`,
		`CREATE VIEW billing_pwn AS SELECT * FROM billing_plans`,
		`CREATE RULE pwn AS ON SELECT TO billing_plans DO INSTEAD NOTHING`,
		`REINDEX TABLE billing_plans`,
		`CLUSTER billing_plans USING billing_plans_pkey`,
		`SET ROLE postgres`,
	} {
		err := pgx.BeginFunc(ctx, db.App, func(tx pgx.Tx) error {
			_, err := tx.Exec(ctx, q)
			return err
		})
		if err == nil {
			t.Errorf("la app pudo ejecutar %q", q)
		}
	}

	if _, err := db.App.CopyFrom(ctx, pgx.Identifier{"billing_plans"},
		[]string{"code", "name", "monthly_price", "included_users", "extra_user_price", "adds", "position"},
		pgx.CopyFromRows([][]any{{"y", "Y", 1, 1, 1, []string{}, 98}})); err == nil {
		t.Errorf("la app pudo hacer COPY a billing_plans")
	}

	// GRANT sin ser dueño no da error (PostgreSQL solo avisa "no privileges
	// were granted"): se intenta y se mira el resultado abajo.
	for _, q := range []string{`GRANT ALL ON billing_plans TO app_user`, `GRANT ALL ON billing_plans TO PUBLIC`} {
		_, _ = db.App.Exec(ctx, q)
	}

	// Los privilegios efectivos: solo SELECT, para app_user y para app_login.
	for _, role := range []string{"app_user", "app_login", "public"} {
		var privs []string
		for _, p := range []string{"SELECT", "INSERT", "UPDATE", "DELETE", "TRUNCATE", "REFERENCES", "TRIGGER", "MAINTAIN"} {
			var ok bool
			if err := db.Owner.QueryRow(ctx, `SELECT has_table_privilege($1, 'billing_plans', $2)`, role, p).Scan(&ok); err != nil {
				t.Fatalf("has_table_privilege(%s, %s): %v", role, p, err)
			}
			if ok {
				privs = append(privs, p)
			}
		}
		want := []string{"SELECT"}
		if role == "public" {
			want = nil
		}
		if !slices.Equal(privs, want) {
			t.Errorf("%s tiene %v sobre billing_plans, se esperaba %v", role, privs, want)
		}
	}

	// Nada cambió.
	again, err := infrastructure.NewPostgresCatalog(database.NewTxManager(db.App)).Plans(ctx)
	if err != nil || !reflect.DeepEqual(again, plans) {
		t.Errorf("el catálogo cambió: %+v (%v)", again, err)
	}
}

// Los CHECK de la tabla atajan lo que el operador (Fase 2) o una migración
// futura podrían cargar mal: un agregado NULL rompería Plans() con un error
// de Scan, y un nombre o código vacío saldría tal cual en la landing.
func TestAdv_Catalog_TableRejectsBrokenRows(t *testing.T) {
	if testing.Short() {
		t.Skip("integración")
	}
	db := testkit.NewPostgres(t)
	ctx := t.Context()
	for name, q := range map[string]string{
		"precio negativo":          `INSERT INTO billing_plans VALUES ('a', 'A', -1, 1, 0, '{x}', 10)`,
		"0 usuarios":               `INSERT INTO billing_plans VALUES ('b', 'B', 1, 0, 0, '{x}', 11)`,
		"agregado NULL":            `INSERT INTO billing_plans VALUES ('c', 'C', 1, 1, 0, ARRAY[NULL]::text[], 12)`,
		"código vacío":             `INSERT INTO billing_plans VALUES ('', 'D', 1, 1, 0, '{x}', 13)`,
		"nombre vacío":             `INSERT INTO billing_plans VALUES ('e', '', 1, 1, 0, '{x}', 14)`,
		"agregados vacíos ('{}')":  `INSERT INTO billing_plans VALUES ('f', 'F', 1, 1, 0, '{}', 15)`,
		"arreglo multidimensional": `INSERT INTO billing_plans VALUES ('g', 'G', 1, 1, 0, '{{a,b},{c,d}}', 16)`,
	} {
		err := pgx.BeginFunc(ctx, db.Owner, func(tx pgx.Tx) error {
			_, err := tx.Exec(ctx, q)
			return err
		})
		if err == nil {
			t.Errorf("%s: la tabla aceptó %q", name, q)
		}
	}
}

// Impacto de la fila anterior: con un solo agregado NULL (que la tabla
// acepta), Plans() falla entero y nadie ve ningún plan.
func TestAdv_Catalog_OneNullAddBreaksTheWholeCatalog(t *testing.T) {
	if testing.Short() {
		t.Skip("integración")
	}
	db := testkit.NewPostgres(t)
	ctx := t.Context()
	if _, err := db.Owner.Exec(ctx, `UPDATE billing_plans SET adds = adds || ARRAY[NULL]::text[] WHERE code = 'plan-90'`); err != nil {
		t.Skipf("la tabla ya rechaza agregados NULL: %v", err)
	}
	if _, err := infrastructure.NewPostgresCatalog(database.NewTxManager(db.App)).Plans(ctx); err != nil {
		t.Errorf("un agregado NULL en plan-90 deja sin catálogo a todos: %v", err)
	}
}
