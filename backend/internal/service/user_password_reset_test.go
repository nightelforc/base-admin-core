package service

import (
	"strings"
	"testing"

	"github.com/nightelforc/base-admin-core/backend/pkg/apperr"
)

func TestPasswordResetGuardProtectsSuperAdmin(t *testing.T) {
	ordinary := Actor{UserID: 2, Permissions: []string{"system:user:reset-password"}}
	superAdmin := Actor{UserID: 1, SuperAdmin: true}

	tests := []struct {
		name          string
		actor         Actor
		targetIsSuper bool
		wantDenied    bool
	}{
		{
			name:          "普通管理员重置普通账号",
			actor:         ordinary,
			targetIsSuper: false,
			wantDenied:    false,
		},
		{
			name:          "普通管理员重置超管账号",
			actor:         ordinary,
			targetIsSuper: true,
			wantDenied:    true,
		},
		{
			name:          "超管重置普通账号",
			actor:         superAdmin,
			targetIsSuper: false,
			wantDenied:    false,
		},
		{
			name:          "超管重置自己",
			actor:         superAdmin,
			targetIsSuper: true,
			wantDenied:    false,
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			err := passwordResetGuard(tc.actor, tc.targetIsSuper)
			if !tc.wantDenied {
				if err != nil {
					t.Fatalf("passwordResetGuard = %v, want nil", err)
				}
				return
			}
			if err == nil {
				t.Fatal("passwordResetGuard allowed a non-super admin to reset the super admin password")
			}
			if !apperr.Is(err, apperr.ErrForbidden) {
				t.Fatalf("error = %v, want ErrForbidden", err)
			}
			if !strings.Contains(err.Error(), "只有超级管理员") {
				t.Fatalf("error = %q, want an explanation naming the super admin rule", err.Error())
			}
		})
	}
}
