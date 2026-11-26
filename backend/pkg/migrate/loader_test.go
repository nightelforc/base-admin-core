package migrate

import (
	"strings"
	"testing"
	"testing/fstest"
)

func TestLoadRejectsInvalidFileNames(t *testing.T) {
	t.Parallel()

	names := []string{
		"users.sql",
		"001_init.sql",
		"0001-Init.sql",
		"0001_Init.sql",
		"0001_init.SQL",
		"0001_init.down.sql",
		"0001__init.sql",
		"0001_init-v2.sql",
	}
	for _, name := range names {
		name := name
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			fsys := fstest.MapFS{name: {Data: []byte("SELECT 1;")}}
			if _, err := Load(fsys, "base_"); err == nil {
				t.Fatalf("Load() accepted invalid file name %q", name)
			}
		})
	}
}

func TestLoadRejectsDuplicateNumbers(t *testing.T) {
	t.Parallel()

	fsys := fstest.MapFS{
		"0001_a.sql": {Data: []byte("SELECT 1;")},
		"0001_b.sql": {Data: []byte("SELECT 2;")},
	}
	_, err := Load(fsys, "base_")
	if err == nil {
		t.Fatal("Load() accepted two migrations with the same number")
	}
	if !strings.Contains(err.Error(), "reuses migration number") {
		t.Fatalf("Load() error = %v, want a duplicate-number message", err)
	}
}

func TestLoadRejectsBOM(t *testing.T) {
	t.Parallel()

	fsys := fstest.MapFS{
		"0001_init.sql": {Data: []byte("\xEF\xBB\xBFSELECT 1;")},
	}
	if _, err := Load(fsys, "base_"); err == nil {
		t.Fatal("Load() accepted a file with a UTF-8 BOM")
	}
}

func TestLoadRejectsCRLF(t *testing.T) {
	t.Parallel()

	fsys := fstest.MapFS{
		"0001_init.sql": {Data: []byte("SELECT 1;\r\n")},
	}
	if _, err := Load(fsys, "base_"); err == nil {
		t.Fatal("Load() accepted CRLF line endings")
	}
}

func TestLoadRejectsEmptyOrCommentOnly(t *testing.T) {
	t.Parallel()

	cases := map[string]string{
		"empty":        "  \n\t\n",
		"comment only": "-- nothing to do here\n/* nor here */\n",
	}
	for name, body := range cases {
		body := body
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			fsys := fstest.MapFS{"0001_init.sql": {Data: []byte(body)}}
			if _, err := Load(fsys, "base_"); err == nil {
				t.Fatal("Load() accepted a migration without any SQL statement")
			}
		})
	}
}

func TestLoadAllowsGapsBetweenNumbers(t *testing.T) {
	t.Parallel()

	fsys := fstest.MapFS{
		"0001_a.sql": {Data: []byte("SELECT 1;")},
		"0005_b.sql": {Data: []byte("SELECT 2;")},
	}
	files, err := Load(fsys, "base_")
	if err != nil {
		t.Fatalf("Load() error = %v", err)
	}
	if len(files) != 2 {
		t.Fatalf("Load() returned %d files, want 2", len(files))
	}
	if files[0].Name != "0001_a.sql" || files[1].Name != "0005_b.sql" {
		t.Fatalf("Load() order = %s, %s", files[0].Name, files[1].Name)
	}
}
