package seed

import (
	"context"
	"io"
	"log/slog"
	"testing"

	"github.com/nightelforc/base-admin-core/backend/internal/repository"
)

// All 里的每个 seeder 都必须可执行；注册顺序就是执行顺序，依赖别人的 seeder
// 必须排在后面（目前为空，RBAC 模型定稿后再按 roles → menus → grants 加入）。
func TestAllSeedersAreRegistered(t *testing.T) {
	t.Parallel()

	if err := validate(All); err != nil {
		t.Fatalf("seed.All is invalid: %v", err)
	}
}

func TestRunWithoutSeedersIsNoop(t *testing.T) {
	t.Parallel()

	log := slog.New(slog.NewTextHandler(io.Discard, nil))
	applied, err := Run(context.Background(), repository.Base{}, nil, log)
	if err != nil {
		t.Fatalf("Run() error = %v", err)
	}
	if applied != 0 {
		t.Fatalf("Run() applied = %d, want 0", applied)
	}
}

func TestRunRejectsInvalidSeeders(t *testing.T) {
	t.Parallel()

	log := slog.New(slog.NewTextHandler(io.Discard, nil))
	noop := func(context.Context, repository.Base) error { return nil }

	cases := []struct {
		name    string
		seeders []Seeder
	}{
		{name: "empty name", seeders: []Seeder{{Run: noop}}},
		{name: "duplicate name", seeders: []Seeder{{Name: "a", Run: noop}, {Name: "a", Run: noop}}},
		{name: "nil run", seeders: []Seeder{{Name: "a"}}},
	}
	for _, tc := range cases {
		if _, err := Run(context.Background(), repository.Base{}, tc.seeders, log); err == nil {
			t.Fatalf("%s: Run() error = nil, want error", tc.name)
		}
	}
}
