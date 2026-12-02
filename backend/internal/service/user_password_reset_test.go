package service

import (
	"strings"
	"testing"

	"github.com/nightelforc/base-admin-core/backend/pkg/apperr"
)

func TestPasswordResetGuard(t *testing.T) {
	ordinary := Actor{UserID: 2, Permissions: []string{"system:user:reset-password"}}
	superAdmin := Actor{UserID: 1, SuperAdmin: true}

	tests := []struct {
		name            string
		actor           Actor
		targetID        int64
		targetIsSuper   bool
		targetCodes     []string
		wantDenied      bool
		wantMessagePart string
	}{
		{
			name:     "普通管理员重置没有额外权限的账号",
			actor:    ordinary,
			targetID: 3,
		},
		{
			name:        "普通管理员重置同级账号",
			actor:       ordinary,
			targetID:    3,
			targetCodes: []string{"system:user:reset-password"},
		},
		{
			name:            "普通管理员重置拥有未持有权限的账号",
			actor:           ordinary,
			targetID:        3,
			targetCodes:     []string{"system:menu:update"},
			wantDenied:      true,
			wantMessagePart: "system:menu:update",
		},
		{
			name:            "缺少多个权限码时全部列出",
			actor:           ordinary,
			targetID:        3,
			targetCodes:     []string{"system:menu:update", "system:role:assign"},
			wantDenied:      true,
			wantMessagePart: "system:role:assign",
		},
		{
			name:            "普通管理员重置超管账号",
			actor:           ordinary,
			targetID:        3,
			targetIsSuper:   true,
			wantDenied:      true,
			wantMessagePart: "只有超级管理员",
		},
		{
			name:        "普通管理员重置自己",
			actor:       ordinary,
			targetID:    2,
			targetCodes: []string{"system:menu:update"},
		},
		{
			name:        "超管重置普通账号",
			actor:       superAdmin,
			targetID:    3,
			targetCodes: []string{"system:menu:update"},
		},
		{
			name:          "超管重置超管账号",
			actor:         superAdmin,
			targetID:      3,
			targetIsSuper: true,
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			err := passwordResetGuard(tc.actor, tc.targetID, tc.targetIsSuper, tc.targetCodes)
			if !tc.wantDenied {
				if err != nil {
					t.Fatalf("passwordResetGuard = %v, want nil", err)
				}
				return
			}
			if err == nil {
				t.Fatal("passwordResetGuard allowed the reset")
			}
			if !apperr.Is(err, apperr.ErrForbidden) {
				t.Fatalf("error = %v, want ErrForbidden", err)
			}
			if !strings.Contains(err.Error(), tc.wantMessagePart) {
				t.Fatalf("error = %q, want it to contain %q", err.Error(), tc.wantMessagePart)
			}
		})
	}
}
