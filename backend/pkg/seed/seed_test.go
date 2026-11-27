package seed

import (
	"context"
	"testing"
)

func TestValidateRejectsInvalidSeeders(t *testing.T) {
	t.Parallel()

	noop := func(context.Context, Tx) error { return nil }

	cases := []struct {
		name    string
		seeders []Seeder
	}{
		{name: "empty name", seeders: []Seeder{{Run: noop}}},
		{name: "duplicate name", seeders: []Seeder{{Name: "a", Run: noop}, {Name: "a", Run: noop}}},
		{name: "nil run", seeders: []Seeder{{Name: "a"}}},
	}
	for _, tc := range cases {
		if err := Validate(tc.seeders); err == nil {
			t.Fatalf("%s: Validate() error = nil, want error", tc.name)
		}
	}
}

func TestRunWithoutSeedersIsNoop(t *testing.T) {
	t.Parallel()

	results, err := Run(context.Background(), Options{}, nil)
	if err != nil {
		t.Fatalf("Run() error = %v", err)
	}
	if len(results) != 0 {
		t.Fatalf("Run() results = %d, want 0", len(results))
	}
}

func TestRunWithoutDatabaseFailsWhenSeedersExist(t *testing.T) {
	t.Parallel()

	noop := func(context.Context, Tx) error { return nil }
	if _, err := Run(context.Background(), Options{}, []Seeder{{Name: "a", Run: noop}}); err == nil {
		t.Fatal("Run() accepted a seeder without a database")
	}
}

func TestTxTableUsesResolver(t *testing.T) {
	t.Parallel()

	tx := Tx{table: func(name string) string { return "core_" + name }}
	if got := tx.Table("roles"); got != "core_roles" {
		t.Fatalf("Tx.Table() = %q, want %q", got, "core_roles")
	}
}
