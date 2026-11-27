package migrate

import (
	"context"
	"errors"
	"testing"
	"testing/fstest"
)

func TestResetRequiresPrefix(t *testing.T) {
	_, err := Reset(context.Background(), Options{
		FS:     fstest.MapFS{"0001_init.sql": &fstest.MapFile{Data: []byte("SELECT 1;")}},
		DSN:    "postgres://user:pass@127.0.0.1:1/db",
		Prefix: "",
	}, true)
	if !errors.Is(err, ErrResetWithoutPrefix) {
		t.Fatalf("Reset() error = %v, want ErrResetWithoutPrefix", err)
	}
}

func TestDropTablesStatement(t *testing.T) {
	got := dropTablesStatement([]string{"core_users", `weird"name`})
	want := `DROP TABLE IF EXISTS "core_users", "weird""name" CASCADE`
	if got != want {
		t.Fatalf("dropTablesStatement() = %q, want %q", got, want)
	}
}
