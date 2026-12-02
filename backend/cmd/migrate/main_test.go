package main

import (
	"context"
	"strings"
	"testing"
)

func TestRun_WithoutMigrationsURL_FailsNamingTheVariable(t *testing.T) {
	err := run(context.Background(), func(string) string { return "" })
	if err == nil || !strings.Contains(err.Error(), "MIGRATIONS_DATABASE_URL") {
		t.Fatalf("err = %v", err)
	}
}
