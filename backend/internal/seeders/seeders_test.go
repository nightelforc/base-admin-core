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

	// 初始化只创建 super_admin：它是引导账号的专有身份，不参与角色管理，
	// 其他角色与全部授权都由超管创建（ADR §7.1）。
	want := []string{model.RoleCodeSuperAdmin}
	if len(baselineRoles) != len(want) {
		t.Fatalf("baselineRoles = %d, want %d", len(baselineRoles), len(want))
	}
	for i, role := range baselineRoles {
		if role.Code != want[i] {
			t.Errorf("baselineRoles[%d].Code = %q, want %q", i, role.Code, want[i])
		}
		if role.Name == "" {
			t.Errorf("role %q has empty name", role.Code)
		}
	}
}

// 初始化不允许预置角色授权：所有 grants 从超管在界面里创建开始。
func TestNoBaselineGrants(t *testing.T) {
	t.Parallel()

	names := make([]string, 0, len(All))
	for _, seeder := range All {
		names = append(names, seeder.Name)
	}
	if got := strings.Join(names, ","); got != "roles,menus" {
		t.Errorf("seeders.All = %q, want %q", got, "roles,menus")
	}
}

func TestBaselineMenus(t *testing.T) {
	t.Parallel()

	if len(baselineMenus) != 21 {
		t.Fatalf("baselineMenus = %d, want 21 (2 catalogs + 6 menus + 13 buttons)", len(baselineMenus))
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
	// 16 个不同的码：4 个页面 list 码 + 13 个按钮节点上的 12 个动作码。
	allCodes := make(map[string]bool)
	for _, menu := range baselineMenus {
		if menu.Permission != "" {
			allCodes[menu.Permission] = true
		}
	}
	if len(allCodes) != 16 {
		t.Errorf("distinct permission codes = %d, want 16", len(allCodes))
	}

	// 下线菜单不能又出现在基线里，否则 seed 会先建行再软删，语义自相矛盾。
	for _, name := range retiredMenuNames {
		if names[name] {
			t.Errorf("retired menu %q is still in baselineMenus", name)
		}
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
