package seeders

import "github.com/nightelforc/base-admin-core/backend/internal/model"

// Baseline data lives here so the seeders and the tests read the same list.
// Field semantics follow docs/adr/0001-rbac-permission-model.md §7.

type roleSeed struct {
	Code        string
	Name        string
	Description string
	Sort        int
}

// baselineRoles are created on the first deploy and kept as built_in = true.
// super_admin never receives grant rows: its permissions come from the code
// short-circuit at authentication time.
var baselineRoles = []roleSeed{
	{model.RoleCodeSuperAdmin, "超级管理员", "内置角色，按 code 短路持有全部权限", 1},
	{model.RoleCodeAdmin, "管理员", "除菜单管理写操作外的全部权限", 2},
	{model.RoleCodeReadonly, "纯浏览", "全部页面可见，无写操作权限", 3},
}

type menuSeed struct {
	Name       string
	Parent     string // parent Name, empty for roots
	Type       string
	Title      string
	Path       string
	Component  string
	Icon       string
	Permission string
	Sort       int
	AffixTab   bool
}

// baselineMenus is ordered parents-first: the seeder resolves Parent by name.
var baselineMenus = []menuSeed{
	{
		Name: "Dashboard", Type: model.MenuTypeCatalog, Title: "概览",
		Path: "/dashboard", Icon: "lucide:layout-dashboard", Sort: 1,
	},
	{
		Name: "Workbench", Parent: "Dashboard", Type: model.MenuTypeMenu, Title: "工作台",
		Path: "/dashboard/workbench", Component: "/dashboard/index", Sort: 1, AffixTab: true,
	},
	{
		Name: "System", Type: model.MenuTypeCatalog, Title: "系统管理",
		Path: "/system", Icon: "lucide:settings", Sort: 2,
	},
	{
		Name: "SystemUser", Parent: "System", Type: model.MenuTypeMenu, Title: "用户管理",
		Path: "/system/user", Component: "/system/user/index",
		Icon: "lucide:users", Permission: model.PermUserList, Sort: 1,
	},
	{
		Name: "SystemUserCreate", Parent: "SystemUser", Type: model.MenuTypeButton, Title: "新增用户",
		Permission: model.PermUserCreate, Sort: 1,
	},
	{
		Name: "SystemUserUpdate", Parent: "SystemUser", Type: model.MenuTypeButton, Title: "编辑用户",
		Permission: model.PermUserUpdate, Sort: 2,
	},
	{
		Name: "SystemUserDelete", Parent: "SystemUser", Type: model.MenuTypeButton, Title: "删除用户",
		Permission: model.PermUserDelete, Sort: 3,
	},
	{
		Name: "SystemUserExport", Parent: "SystemUser", Type: model.MenuTypeButton, Title: "导出用户",
		Permission: model.PermUserExport, Sort: 4,
	},
	{
		Name: "SystemUserResetPassword", Parent: "SystemUser", Type: model.MenuTypeButton, Title: "重置密码",
		Permission: model.PermUserResetPassword, Sort: 5,
	},
	{
		Name: "SystemRole", Parent: "System", Type: model.MenuTypeMenu, Title: "角色管理",
		Path: "/system/role", Component: "/system/role/index",
		Icon: "lucide:shield-check", Permission: model.PermRoleList, Sort: 2,
	},
	{
		Name: "SystemRoleCreate", Parent: "SystemRole", Type: model.MenuTypeButton, Title: "新增角色",
		Permission: model.PermRoleCreate, Sort: 1,
	},
	{
		Name: "SystemRoleUpdate", Parent: "SystemRole", Type: model.MenuTypeButton, Title: "编辑角色",
		Permission: model.PermRoleUpdate, Sort: 2,
	},
	{
		Name: "SystemRoleDelete", Parent: "SystemRole", Type: model.MenuTypeButton, Title: "删除角色",
		Permission: model.PermRoleDelete, Sort: 3,
	},
	{
		Name: "SystemRoleAssign", Parent: "SystemRole", Type: model.MenuTypeButton, Title: "分配权限",
		Permission: model.PermRoleAssign, Sort: 4,
	},
	{
		Name: "SystemMenu", Parent: "System", Type: model.MenuTypeMenu, Title: "菜单管理",
		Path: "/system/menu", Component: "/system/menu/index",
		Icon: "lucide:menu", Permission: model.PermMenuList, Sort: 3,
	},
	{
		Name: "SystemMenuCreate", Parent: "SystemMenu", Type: model.MenuTypeButton, Title: "新增菜单",
		Permission: model.PermMenuCreate, Sort: 1,
	},
	{
		Name: "SystemMenuUpdate", Parent: "SystemMenu", Type: model.MenuTypeButton, Title: "编辑菜单",
		Permission: model.PermMenuUpdate, Sort: 2,
	},
	{
		Name: "SystemMenuDelete", Parent: "SystemMenu", Type: model.MenuTypeButton, Title: "删除菜单",
		Permission: model.PermMenuDelete, Sort: 3,
	},
	{
		Name: "SystemLoginLog", Parent: "System", Type: model.MenuTypeMenu, Title: "登录日志",
		Path: "/system/log/login", Component: "/system/log/login/index",
		Icon: "lucide:log-in", Permission: model.PermLogList, Sort: 4,
	},
	{
		Name: "SystemLoginLogExport", Parent: "SystemLoginLog", Type: model.MenuTypeButton, Title: "导出登录日志",
		Permission: model.PermLogExport, Sort: 1,
	},
	{
		Name: "SystemOperationLog", Parent: "System", Type: model.MenuTypeMenu, Title: "操作日志",
		Path: "/system/log/operation", Component: "/system/log/operation/index",
		Icon: "lucide:history", Permission: model.PermLogList, Sort: 5,
	},
	{
		Name: "SystemOperationLogExport", Parent: "SystemOperationLog", Type: model.MenuTypeButton, Title: "导出操作日志",
		Permission: model.PermLogExport, Sort: 1,
	},
}

// baselineGrants lists the nodes each built-in role receives. Entries are menu
// Names; the grants seeder resolves them to IDs. super_admin is absent by design.
var baselineGrants = map[string][]string{
	model.RoleCodeAdmin: {
		"Dashboard", "Workbench",
		"System", "SystemUser",
		"SystemUserCreate", "SystemUserUpdate", "SystemUserDelete", "SystemUserExport", "SystemUserResetPassword",
		"SystemRole", "SystemRoleCreate", "SystemRoleUpdate", "SystemRoleDelete", "SystemRoleAssign",
		"SystemMenu",
		"SystemLoginLog", "SystemLoginLogExport",
		"SystemOperationLog", "SystemOperationLogExport",
	},
	model.RoleCodeReadonly: {
		"Dashboard", "Workbench",
		"System", "SystemUser", "SystemRole", "SystemMenu", "SystemLoginLog", "SystemOperationLog",
	},
}
