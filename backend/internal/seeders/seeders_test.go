package seeders

import (
	"fmt"
	"strings"
	"testing"

	"github.com/nightelforc/base-admin-core/backend/internal/model"
	"github.com/nightelforc/base-admin-core/backend/pkg/seed"
)

// 注册表本身必须合法：名称唯一、Run 非空。执行器会在跑任何 seeder 之前再校验
// 一次，这个测试让 CI/本地编译期就能发现注册错误。
func TestAllSeedersAreValid(t *testing.T) {
	t.Parallel()

	if err := seed.Validate(All); err != nil {
		t.Fatalf("seeders.All is invalid: %v", err)
	}
}

func TestBaselineRoles(t *testing.T) {
	t.Parallel()

	want := []string{model.RoleCodeSuperAdmin, model.RoleCodeAdmin, model.RoleCodeReadonly}
	if len(baselineRoles) != len(want) {
		t.Fatalf("baselineRoles = %d, want %d", len(baselineRoles), len(want))
	}
	seen := make(map[string]bool, len(baselineRoles))
	for i, role := range baselineRoles {
		if role.Code != want[i] {
			t.Errorf("baselineRoles[%d].Code = %q, want %q", i, role.Code, want[i])
		}
		if seen[role.Code] {
			t.Errorf("duplicate role code %q", role.Code)
		}
		seen[role.Code] = true
		if role.Name == "" {
			t.Errorf("role %q has empty name", role.Code)
		}
	}
}

func TestBaselineMenus(t *testing.T) {
	t.Parallel()

	if len(baselineMenus) != 22 {
		t.Fatalf("baselineMenus = %d, want 22 (2 catalogs + 6 menus + 14 buttons)", len(baselineMenus))
	}
	names := make(map[string]bool, len(baselineMenus))
	for _, menu := range baselineMenus {
		if names[menu.Name] {
			t.Errorf("duplicate menu name %q", menu.Name)
		}
		if menu.Parent != "" && !names[menu.Parent] {
			t.Errorf("menu %q references parent %q which is missing or comes later", menu.Name, menu.Parent)
		}
		names[menu.Name] = true
		if !model.IsValidMenuType(menu.Type) {
			t.Errorf("menu %q has invalid type %q", menu.Name, menu.Type)
		}
		if menu.Title == "" {
			t.Errorf("menu %q has empty title", menu.Name)
		}
		if menu.Sort <= 0 {
			t.Errorf("menu %q has non-positive sort %d", menu.Name, menu.Sort)
		}
		if err := checkMenuShape(menu); err != nil {
			t.Errorf("menu %q: %v", menu.Name, err)
		}
	}
	// 17 个不同的码：页面 6 个 list + 按钮 11 个动作。
	allCodes := make(map[string]bool)
	for _, menu := range baselineMenus {
		if menu.Permission != "" {
			allCodes[menu.Permission] = true
		}
	}
	if len(allCodes) != 17 {
		t.Errorf("distinct permission codes = %d, want 17", len(allCodes))
	}
}

func checkMenuShape(menu menuSeed) error {
	switch menu.Type {
	case model.MenuTypeCatalog:
		if !strings.HasPrefix(menu.Path, "/") || menu.Component != "" || menu.Permission != "" {
			return fmt.Errorf("catalog 需要 / 开头的 path，且 component/permission 为空")
		}
	case model.MenuTypeMenu:
		if !strings.HasPrefix(menu.Path, "/") || !strings.HasPrefix(menu.Component, "/") {
			return fmt.Errorf("menu 需要 / 开头的 path 与 component")
		}
		if menu.Permission != "" && model.PermissionAction(menu.Permission) != model.PermActionList {
			return fmt.Errorf("页面 permission 的动作必须是 list")
		}
	case model.MenuTypeButton:
		if menu.Parent == "" || menu.Path != "" || menu.Component != "" {
			return fmt.Errorf("button 必须有上级，且没有 path/component")
		}
		if !model.IsValidPermissionCode(menu.Permission) {
			return fmt.Errorf("button 需要合法 permission")
		}
		if model.PermissionAction(menu.Permission) == model.PermActionList {
			return fmt.Errorf("button 的动作不能是 list")
		}
	}
	return nil
}

func TestBaselineGrants(t *testing.T) {
	t.Parallel()

	menus := make(map[string]menuSeed, len(baselineMenus))
	for _, menu := range baselineMenus {
		menus[menu.Name] = menu
	}
	if _, ok := baselineGrants[model.RoleCodeSuperAdmin]; ok {
		t.Error("super_admin must not receive grant rows: its permissions come from the code short-circuit")
	}
	seen := make(map[string]bool)
	for role, names := range baselineGrants {
		if role != model.RoleCodeAdmin && role != model.RoleCodeReadonly {
			t.Errorf("unexpected built-in role in baselineGrants: %q", role)
		}
		for _, name := range names {
			menu, ok := menus[name]
			if !ok {
				t.Errorf("grant %s -> %q: unknown menu", role, name)
				continue
			}
			if seen[role+"/"+name] {
				t.Errorf("duplicate grant %s -> %q", role, name)
			}
			seen[role+"/"+name] = true
			if role == model.RoleCodeReadonly && menu.Type == model.MenuTypeButton {
				t.Errorf("readonly must not receive button %q", name)
			}
		}
	}

	readonlyRoutable := 0
	for _, name := range baselineGrants[model.RoleCodeReadonly] {
		if menus[name].Type != model.MenuTypeButton {
			readonlyRoutable++
		}
	}
	if readonlyRoutable != 8 {
		t.Errorf("readonly routable grants = %d, want 8 (2 catalogs + 6 menus)", readonlyRoutable)
	}

	adminNames := make(map[string]bool)
	for _, name := range baselineGrants[model.RoleCodeAdmin] {
		adminNames[name] = true
	}
	for _, name := range []string{"SystemMenuCreate", "SystemMenuUpdate", "SystemMenuDelete"} {
		if adminNames[name] {
			t.Errorf("admin must not receive %q: menu writes are super-admin only", name)
		}
	}
	for _, name := range []string{"Dashboard", "Workbench", "SystemUserDelete", "SystemRoleAssign", "SystemLoginLogExport"} {
		if !adminNames[name] {
			t.Errorf("admin is missing baseline grant %q", name)
		}
	}
}
