package infrastructure_test

import (
	"bytes"
	"encoding/json"
	"os"
	"reflect"
	"testing"

	"github.com/ARamosA0/WP_CRM/backend/internal/modules/billing/domain"
	"github.com/ARamosA0/WP_CRM/backend/internal/modules/billing/infrastructure"
	"github.com/ARamosA0/WP_CRM/backend/internal/platform/database"
	"github.com/ARamosA0/WP_CRM/backend/tests/testkit"
)

// catalogFile is the catalog the landing shows (catalog/plans.json, at the
// root of the repository): the migration must load the same plans.
const catalogFile = "../../../../../catalog/plans.json"

type catalogJSON struct {
	Currency string `json:"currency"`
	Plans    []struct {
		Code           string   `json:"code"`
		Name           string   `json:"name"`
		MonthlyPrice   int      `json:"monthly_price"`
		IncludedUsers  int      `json:"included_users"`
		ExtraUserPrice int      `json:"extra_user_price"`
		Adds           []string `json:"adds"`
	} `json:"plans"`
}

func readCatalogFile(t *testing.T) []domain.Plan {
	t.Helper()
	raw, err := os.ReadFile(catalogFile)
	if err != nil {
		t.Fatal(err)
	}
	var c catalogJSON
	dec := json.NewDecoder(bytes.NewReader(raw))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&c); err != nil {
		t.Fatalf("leer %s: %v", catalogFile, err)
	}
	if c.Currency != "PEN" {
		t.Fatalf("moneda del catálogo = %q, se esperaba PEN", c.Currency)
	}
	plans := make([]domain.Plan, 0, len(c.Plans))
	for _, p := range c.Plans {
		plans = append(plans, domain.Plan{
			Code:           p.Code,
			Name:           p.Name,
			MonthlyPrice:   p.MonthlyPrice,
			IncludedUsers:  p.IncludedUsers,
			ExtraUserPrice: p.ExtraUserPrice,
			Adds:           p.Adds,
		})
	}
	return plans
}

func TestCatalog_TheMigrationLoadsThePlansOfTheCatalogFile(t *testing.T) {
	if testing.Short() {
		t.Skip("integración")
	}
	db := testkit.NewPostgres(t)
	catalog := infrastructure.NewPostgresCatalog(database.NewTxManager(db.App))

	got, err := catalog.Plans(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	want := readCatalogFile(t)
	if !reflect.DeepEqual(got, want) {
		t.Errorf("planes en la base:\n%+v\nen %s:\n%+v", got, catalogFile, want)
	}
}

func TestCatalog_TheAppCannotChangeThePlans(t *testing.T) {
	if testing.Short() {
		t.Skip("integración")
	}
	db := testkit.NewPostgres(t)
	for _, q := range []string{
		`UPDATE billing_plans SET monthly_price = 0`,
		`DELETE FROM billing_plans`,
		`INSERT INTO billing_plans (code, name, monthly_price, included_users, extra_user_price, adds, position)
		 VALUES ('x', 'X', 1, 1, 1, '{}', 99)`,
	} {
		if _, err := db.App.Exec(t.Context(), q); err == nil {
			t.Errorf("la app pudo ejecutar %q", q)
		}
	}
}
