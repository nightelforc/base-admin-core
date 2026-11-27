package migrate

import (
	"errors"
	"strings"
	"testing"
)

func TestStateSummary(t *testing.T) {
	state := State{
		Pending:  []string{"0002_seed_runs.sql"},
		Modified: []Modified{{Name: "0001_init.sql"}},
		Missing:  []string{"0000_gone.sql"},
	}
	want := "pending=1 modified=1 missing=1"
	if got := state.Summary(); got != want {
		t.Fatalf("Summary() = %q, want %q", got, want)
	}
}

func TestNotReadyError(t *testing.T) {
	err := &NotReadyError{State: State{Pending: []string{"0002_seed_runs.sql"}}}
	got := err.Error()
	if !strings.Contains(got, "pending=1") {
		t.Fatalf("Error() = %q, want it to mention pending=1", got)
	}
	if !strings.Contains(got, "not up to date") {
		t.Fatalf("Error() = %q, want it to say the schema is not up to date", got)
	}
}

func TestNotReadyErrorMatchesAs(t *testing.T) {
	var target *NotReadyError
	err := &NotReadyError{State: State{Missing: []string{"0000_gone.sql"}}}
	if !errors.As(err, &target) {
		t.Fatal("errors.As did not match *NotReadyError")
	}
	if target.State.Summary() != "pending=0 modified=0 missing=1" {
		t.Fatalf("unexpected state: %s", target.State.Summary())
	}
}
