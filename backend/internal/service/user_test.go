package service

import (
	"testing"

	"github.com/nightelforc/base-admin-core/backend/internal/model"
)

func TestStatusChangeNeedsSessionRevoke(t *testing.T) {
	t.Parallel()

	cases := []struct {
		name string
		from int16
		to   int16
		want bool
	}{
		{"启用 -> 停用", model.StatusEnabled, model.StatusDisabled, true},
		{"停用 -> 启用", model.StatusDisabled, model.StatusEnabled, true},
		{"停用 -> 停用", model.StatusDisabled, model.StatusDisabled, true},
		{"启用 -> 启用", model.StatusEnabled, model.StatusEnabled, false},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			if got := statusChangeNeedsSessionRevoke(tc.from, tc.to); got != tc.want {
				t.Errorf("statusChangeNeedsSessionRevoke(%d, %d) = %v, want %v", tc.from, tc.to, got, tc.want)
			}
		})
	}
}
