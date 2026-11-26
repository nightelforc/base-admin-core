package migrate

import "testing"

func TestSplitStatements(t *testing.T) {
	t.Parallel()

	cases := []struct {
		name   string
		script string
		want   int
	}{
		{"single", "SELECT 1;", 1},
		{"no trailing semicolon", "SELECT 1", 1},
		{"two", "SELECT 1; SELECT 2;", 2},
		{"semicolon in string", "SELECT ';';", 1},
		{"semicolon in identifier", `SELECT ";" FROM t;`, 1},
		{"line comment", "SELECT 1; -- ;\nSELECT 2;", 2},
		{"trailing block comment", "SELECT 1; /* ; */", 1},
		{"nested block comment", "SELECT 1; /* /* ; */ ; */", 1},
		{"dollar quoted", "CREATE FUNCTION f() RETURNS void AS $$ BEGIN PERFORM 1; END $$ LANGUAGE plpgsql;", 1},
		{"tagged dollar quoted", "CREATE FUNCTION f() RETURNS void AS $body$ BEGIN PERFORM 1; END $body$ LANGUAGE plpgsql;", 1},
		{"empty", "  \n-- only a comment\n/* and another */\n", 0},
	}
	for _, tc := range cases {
		tc := tc
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			if got := len(splitStatements(tc.script)); got != tc.want {
				t.Fatalf("splitStatements(%q) = %d statements, want %d", tc.script, got, tc.want)
			}
		})
	}
}

func TestNoTransactionDirectiveOnlyInLeadingComments(t *testing.T) {
	t.Parallel()

	cases := []struct {
		name   string
		script string
		want   bool
	}{
		{"leading", "-- migrate:no-transaction\nCREATE INDEX CONCURRENTLY i ON t (c);", true},
		{"after blank lines", "\n\n-- migrate:no-transaction\nSELECT 1;", true},
		{"after SQL", "SELECT 1;\n-- migrate:no-transaction\n", false},
		{"block comment", "/* migrate:no-transaction */\nSELECT 1;", false},
		{"absent", "SELECT 1;", false},
	}
	for _, tc := range cases {
		tc := tc
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			if got := noTransaction(tc.script); got != tc.want {
				t.Fatalf("noTransaction(%q) = %v, want %v", tc.script, got, tc.want)
			}
		})
	}
}

func TestValidateNoTransaction(t *testing.T) {
	t.Parallel()

	valid := File{
		Name: "0002_index.sql",
		SQL:  "-- migrate:no-transaction\nCREATE INDEX CONCURRENTLY IF NOT EXISTS i ON t (c);",
	}
	if err := validateNoTransaction(valid); err != nil {
		t.Fatalf("validateNoTransaction() error = %v", err)
	}

	multiple := File{
		Name: "0003_bad.sql",
		SQL:  "-- migrate:no-transaction\nCREATE INDEX i ON t (c);\nCREATE INDEX j ON t (c);",
	}
	if err := validateNoTransaction(multiple); err == nil {
		t.Fatal("validateNoTransaction() accepted two statements in a non-transactional file")
	}

	transactional := File{
		Name: "0004_tx.sql",
		SQL:  "CREATE INDEX i ON t (c);\nCREATE INDEX j ON t (c);",
	}
	if err := validateNoTransaction(transactional); err != nil {
		t.Fatalf("validateNoTransaction() rejected a transactional file: %v", err)
	}
}
