package adversarial_test

import (
	"context"
	"testing"

	"github.com/google/uuid"
)

// Review Focus 2 y §7.4: "Sin app.organization_id fijado, una consulta
// devuelve cero filas, nunca todas. Insertar con el organization_id de
// otro negocio falla". Con dos negocios reales creados por la API, el rol
// de la aplicación (sin BYPASSRLS) no ve ni toca organizations ni
// memberships fuera de su negocio.
func TestAdv_RLS_BusinessesAreIsolatedForTheAppRole(t *testing.T) {
	t.Parallel()
	e := newEnv(t)
	_, pA := e.signup(t, signupBody("a@mail.pe"))
	_, pB := e.signup(t, signupBody("b@mail.pe"))
	orgA, orgB := uuid.MustParse(pA.Organization.ID), uuid.MustParse(pB.Organization.ID)
	ctx := t.Context()

	// Sin negocio: cero filas, tanto en una transacción como en el pool.
	for _, q := range []string{`select count(*) from organizations`, `select count(*) from memberships`} {
		var n int
		if err := e.db.App.QueryRow(ctx, q).Scan(&n); err != nil || n != 0 {
			t.Errorf("pool sin negocio, %s = %d, %v", q, n, err)
		}
		if err := e.m.InTx(ctx, func(ctx context.Context) error {
			return e.m.Q(ctx).QueryRow(ctx, q).Scan(&n)
		}); err != nil || n != 0 {
			t.Errorf("InTx sin negocio, %s = %d, %v", q, n, err)
		}
	}

	// Dentro de A: solo A.
	err := e.m.InOrgTx(ctx, orgA, func(ctx context.Context) error {
		q := e.m.Q(ctx)
		var n int
		if err := q.QueryRow(ctx, `select count(*) from organizations`).Scan(&n); err != nil || n != 1 {
			t.Errorf("A ve %d negocios (%v)", n, err)
		}
		if err := q.QueryRow(ctx, `select count(*) from organizations where id = $1`, orgB).Scan(&n); err != nil || n != 0 {
			t.Errorf("A ve el negocio B: %d (%v)", n, err)
		}
		if err := q.QueryRow(ctx, `select count(*) from memberships where organization_id = $1`, orgB).Scan(&n); err != nil || n != 0 {
			t.Errorf("A ve membresías de B: %d (%v)", n, err)
		}
		tag, err := q.Exec(ctx, `update organizations set name = 'hackeado' where id = $1`, orgB)
		if err != nil || tag.RowsAffected() != 0 {
			t.Errorf("A actualizó B: %v filas, %v", tag.RowsAffected(), err)
		}
		tag, err = q.Exec(ctx, `delete from memberships where organization_id = $1`, orgB)
		if err != nil || tag.RowsAffected() != 0 {
			t.Errorf("A borró membresías de B: %v filas, %v", tag.RowsAffected(), err)
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}

	// Escrituras con el id de otro negocio: cada una en su transacción,
	// porque un error aborta la transacción.
	for name, q := range map[string]string{
		"membresía en B":            `insert into memberships (organization_id, user_id, role, available, in_rotation) values ('` + orgB.String() + `', gen_random_uuid(), 'owner', true, true)`,
		"negocio nuevo con otro id": `insert into organizations (id, name, business_type, timezone, hours, created_at) values (gen_random_uuid(), 'X', 'bodega', 'America/Lima', '{}', now())`,
		"mover A a otro id":         `update organizations set id = gen_random_uuid() where id = '` + orgA.String() + `'`,
		"mover membresía de A a B":  `update memberships set organization_id = '` + orgB.String() + `' where organization_id = '` + orgA.String() + `'`,
	} {
		err := e.m.InOrgTx(ctx, orgA, func(ctx context.Context) error {
			_, err := e.m.Q(ctx).Exec(ctx, q)
			return err
		})
		if err == nil {
			t.Errorf("%s: la escritura pasó", name)
		}
	}
	var name string
	if err := e.db.Owner.QueryRow(ctx, `select name from organizations where id = $1`, orgB).Scan(&name); err != nil || name != "Zapatería Lupita" {
		t.Errorf("B cambió: %q %v", name, err)
	}
	if n := e.count(t, `select count(*) from memberships`); n != 2 {
		t.Errorf("membresías = %d, se esperaban 2", n)
	}
}

// §7.4: la función app_user_memberships, la única puerta a memberships sin
// negocio fijado, devuelve solo las del usuario pedido (no todas) y no
// abre la tabla para el resto de la transacción.
func TestAdv_RLS_UserMembershipsFunctionDoesNotOpenTheTable(t *testing.T) {
	t.Parallel()
	e := newEnv(t)
	_, pA := e.signup(t, signupBody("a@mail.pe"))
	e.signup(t, signupBody("b@mail.pe"))
	ctx := t.Context()
	var fromFn, after int
	err := e.m.InTx(ctx, func(ctx context.Context) error {
		q := e.m.Q(ctx)
		if err := q.QueryRow(ctx, `select count(*) from app_user_memberships($1)`, pA.User.ID).Scan(&fromFn); err != nil {
			return err
		}
		return q.QueryRow(ctx, `select count(*) from memberships`).Scan(&after)
	})
	if err != nil {
		t.Fatal(err)
	}
	if fromFn != 1 || after != 0 {
		t.Errorf("app_user_memberships(A) = %d filas; después, memberships visibles = %d", fromFn, after)
	}
	var all int
	if err := e.db.App.QueryRow(ctx, `select count(*) from app_user_memberships(null)`).Scan(&all); err != nil || all != 0 {
		t.Errorf("app_user_memberships(null) = %d, %v", all, err)
	}
}
