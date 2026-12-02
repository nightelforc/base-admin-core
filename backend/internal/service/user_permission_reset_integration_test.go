package service

import (
	"context"
	"reflect"
	"strings"
	"testing"
	"time"

	"gorm.io/gorm"

	"github.com/nightelforc/base-admin-core/backend/internal/model"
	"github.com/nightelforc/base-admin-core/backend/pkg/apperr"
)

func newTestMenu(t *testing.T, db *gorm.DB, permission string) *model.Menu {
	t.Helper()
	menu := &model.Menu{
		Name:       "btn_" + strings.ReplaceAll(permission, ":", "_"),
		Title:      permission,
		Type:       model.MenuTypeButton,
		Permission: permission,
		Status:     model.StatusEnabled,
	}
	if err := db.Create(menu).Error; err != nil {
		t.Fatalf("create menu %s: %v", permission, err)
	}
	return menu
}

func grantMenu(t *testing.T, db *gorm.DB, roleID, menuID int64) {
	t.Helper()
	link := &model.RoleMenu{RoleID: roleID, MenuID: menuID, CreatedAt: time.Now().UTC()}
	if err := db.Create(link).Error; err != nil {
		t.Fatalf("grant menu %d to role %d: %v", menuID, roleID, err)
	}
}

// TestPotentialPermissionCodesIncludesDisabled 固定"潜在权限"的口径：
// 停用的角色与菜单仍计入，已软删的角色与菜单不再计入。
func TestPotentialPermissionCodesIncludesDisabled(t *testing.T) {
	h := newIntegrationHarness(t)
	ctx := context.Background()

	enabledMenu := newTestMenu(t, h.tx, "test:enabled")
	disabledMenu := newTestMenu(t, h.tx, "test:disabled")
	deletedMenu := newTestMenu(t, h.tx, "test:deleted")
	if err := h.tx.Delete(&model.Menu{}, deletedMenu.ID).Error; err != nil {
		t.Fatalf("soft delete menu: %v", err)
	}

	enabledRole := newTestRole(t, h.tx, "potential_enabled")
	disabledRole := newTestRole(t, h.tx, "potential_disabled")
	if err := h.tx.Model(&model.Role{}).Where("id = ?", disabledRole.ID).Update("status", model.StatusDisabled).Error; err != nil {
		t.Fatalf("disable role: %v", err)
	}
	deletedRole := newTestRole(t, h.tx, "potential_deleted")
	deletedRoleMenu := newTestMenu(t, h.tx, "test:deleted_role")
	if err := h.tx.Delete(&model.Role{}, deletedRole.ID).Error; err != nil {
		t.Fatalf("soft delete role: %v", err)
	}

	grantMenu(t, h.tx, enabledRole.ID, enabledMenu.ID)
	grantMenu(t, h.tx, enabledRole.ID, deletedMenu.ID)
	grantMenu(t, h.tx, disabledRole.ID, disabledMenu.ID)
	grantMenu(t, h.tx, deletedRole.ID, deletedRoleMenu.ID)

	userID, err := h.service.Create(ctx, Actor{SuperAdmin: true}, CreateUserInput{
		Username: newTestUsername(),
		Password: "Passw0rd!",
		RoleIDs:  []int64{enabledRole.ID},
	})
	if err != nil {
		t.Fatalf("create user: %v", err)
	}
	for _, roleID := range []int64{disabledRole.ID, deletedRole.ID} {
		if err := h.tx.Create(&model.UserRole{UserID: userID, RoleID: roleID, CreatedAt: time.Now().UTC()}).Error; err != nil {
			t.Fatalf("assign role %d: %v", roleID, err)
		}
	}

	codes, err := h.users.PotentialPermissionCodes(ctx, userID)
	if err != nil {
		t.Fatalf("PotentialPermissionCodes: %v", err)
	}
	want := []string{"test:disabled", "test:enabled"}
	if !reflect.DeepEqual(codes, want) {
		t.Fatalf("codes = %v, want %v", codes, want)
	}
}

// TestResetPasswordDeniedWhenTargetHasHigherPermissions 验证重置密码前的
// 提权校验：目标账号拥有调用者没有的权限码时拒绝，且密码保持不变。
// 目标角色和菜单即使停用也照样拦，避免重新启用后再越权。
func TestResetPasswordDeniedWhenTargetHasHigherPermissions(t *testing.T) {
	cases := []struct {
		name          string
		disableTarget bool
	}{
		{name: "目标角色与菜单启用"},
		{name: "目标角色与菜单停用", disableTarget: true},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			h := newIntegrationHarness(t)
			ctx := context.Background()

			resetMenu := newTestMenu(t, h.tx, "system:user:reset-password")
			higherMenu := newTestMenu(t, h.tx, "system:menu:update")
			actorRole := newTestRole(t, h.tx, "reset_actor")
			targetRole := newTestRole(t, h.tx, "reset_target")
			if tc.disableTarget {
				if err := h.tx.Model(&model.Menu{}).Where("id = ?", higherMenu.ID).Update("status", model.StatusDisabled).Error; err != nil {
					t.Fatalf("disable target menu: %v", err)
				}
				if err := h.tx.Model(&model.Role{}).Where("id = ?", targetRole.ID).Update("status", model.StatusDisabled).Error; err != nil {
					t.Fatalf("disable target role: %v", err)
				}
			}
			grantMenu(t, h.tx, actorRole.ID, resetMenu.ID)
			grantMenu(t, h.tx, targetRole.ID, higherMenu.ID)

			actorID, err := h.service.Create(ctx, Actor{SuperAdmin: true}, CreateUserInput{
				Username: newTestUsername(),
				Password: "Passw0rd!",
				RoleIDs:  []int64{actorRole.ID},
			})
			if err != nil {
				t.Fatalf("create actor: %v", err)
			}
			targetID, err := h.service.Create(ctx, Actor{SuperAdmin: true}, CreateUserInput{
				Username: newTestUsername(),
				Password: "Passw0rd!",
				RoleIDs:  []int64{targetRole.ID},
			})
			if err != nil {
				t.Fatalf("create target: %v", err)
			}

			var before model.User
			if err := h.tx.First(&before, targetID).Error; err != nil {
				t.Fatalf("load target before reset: %v", err)
			}

			err = h.service.ResetPassword(ctx, Actor{
				UserID:      actorID,
				Permissions: []string{"system:user:reset-password"},
			}, targetID, "NewPassw0rd!")
			if !apperr.Is(err, apperr.ErrForbidden) {
				t.Fatalf("ResetPassword error = %v, want ErrForbidden", err)
			}
			if !strings.Contains(err.Error(), "system:menu:update") {
				t.Fatalf("error = %q, want it to name the missing permission", err.Error())
			}

			var after model.User
			if err := h.tx.First(&after, targetID).Error; err != nil {
				t.Fatalf("load target after reset: %v", err)
			}
			if after.PasswordHash != before.PasswordHash {
				t.Fatal("password hash changed despite the reset being denied")
			}
		})
	}
}
