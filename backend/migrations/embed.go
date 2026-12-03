// Package migrations holds the versioned SQL migrations of the database
// (goose format), embedded so the binaries do not read them from disk.
package migrations

import "embed"

// FS contains the migration files, named NNNNN_description.sql.
//
//go:embed *.sql
var FS embed.FS
