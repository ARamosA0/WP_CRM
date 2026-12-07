// Package domain holds the billing model. In Phase 1 it is only the public
// catalog of plans the landing shows; buying them arrives in Phase 2.
package domain

import "context"

// Plan is a plan of the catalog. Prices are whole soles (PEN) per month.
// Each plan includes everything of the plans before it.
type Plan struct {
	Code string
	Name string
	// MonthlyPrice is the price per month, in soles.
	MonthlyPrice int
	// IncludedUsers counts the owner.
	IncludedUsers int
	// ExtraUserPrice is what each user beyond IncludedUsers costs per month,
	// in soles.
	ExtraUserPrice int
	// Adds is what the plan adds to the one before it.
	Adds []string
}

// Catalog reads the plans, in the order they are offered.
type Catalog interface {
	Plans(ctx context.Context) ([]Plan, error)
}
