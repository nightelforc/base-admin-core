// Package model 存放应用的持久化模型。
//
// 命名说明：所有模型都不实现 gorm 的 Tabler 接口。表名由 GORM 的命名策略生成，
// 并自动加上可配置的 DB_TABLE_PREFIX，因此部署时可以在共享 schema 里给自己的
// 每张表加命名空间（默认 `base_`）。
package model

import "regexp"

// 用户、角色、菜单共用的记录状态值。
const (
	StatusDisabled int16 = 0
	StatusEnabled  int16 = 1
)

// 内置角色 code。super_admin 在认证时按 code 直接匹配，是 seeder 唯一创建的角色，
// 也从不出现在角色接口的返回里：其余角色全部由运营自行创建。
const (
	RoleCodeSuperAdmin = "super_admin"
)

// 菜单类型。类型决定前端如何渲染这条记录。
const (
	MenuTypeCatalog  = "catalog"  // 布局分组节点（component 固定为 BasicLayout）
	MenuTypeMenu     = "menu"     // 布局内的普通页面
	MenuTypeButton   = "button"   // 仅承载权限的节点，不产生路由
	MenuTypeEmbedded = "embedded" // 内嵌 iframe 的页面（component 固定为 IFrameView）
	MenuTypeLink     = "link"     // 新标签页打开的外链
)

// API 层校验的权限码。数据库把同样的字符串存在菜单节点上：
// 页面节点通常带 `xxx:list`，按钮节点带具体动作；角色勾中节点就得到对应的接口权限。
//
// 三条约定：
//   - 能看不等于能导，export 单独成码；
//   - 码允许在多个节点上重复（两个日志页共用 system:log:list），
//     所以 permission 没有唯一索引；
//   - 这里只是给路由和业务代码用的常量，真正的权限集合来自数据库授权。
const (
	PermUserList          = "system:user:list"
	PermUserCreate        = "system:user:create"
	PermUserUpdate        = "system:user:update"
	PermUserDelete        = "system:user:delete"
	PermUserExport        = "system:user:export"
	PermUserResetPassword = "system:user:reset-password"

	PermRoleList   = "system:role:list"
	PermRoleCreate = "system:role:create"
	PermRoleUpdate = "system:role:update"
	PermRoleDelete = "system:role:delete"
	PermRoleAssign = "system:role:assign"
	PermRoleCopy   = "system:role:copy"

	PermMenuList   = "system:menu:list"
	PermMenuCreate = "system:menu:create"
	PermMenuUpdate = "system:menu:update"
	PermMenuDelete = "system:menu:delete"

	PermLogList   = "system:log:list"
	PermLogExport = "system:log:export"
)

// 权限动作是闭集：菜单结构只使用这些值，授权界面让运营从中挑选，
// 而不是自由输入。
const (
	PermActionList          = "list"
	PermActionCreate        = "create"
	PermActionUpdate        = "update"
	PermActionDelete        = "delete"
	PermActionExport        = "export"
	PermActionImport        = "import"
	PermActionAssign        = "assign"
	PermActionCopy          = "copy"
	PermActionResetPassword = "reset-password"
)

// permissionCodePattern 匹配小写的 `{域}:{资源}:{动作}`。
// 每一段都允许连字符（例如 reset-password）。
var permissionCodePattern = regexp.MustCompile(`^[a-z][a-z0-9-]{0,31}:[a-z][a-z0-9-]{0,31}:[a-z][a-z0-9-]{0,31}$`)

// IsValidPermissionCode 判断 code 是否符合权限码格式。
func IsValidPermissionCode(code string) bool {
	return permissionCodePattern.MatchString(code)
}

// PermissionAction 取出权限码里的动作段。
func PermissionAction(code string) string {
	for i := len(code) - 1; i >= 0; i-- {
		if code[i] == ':' {
			return code[i+1:]
		}
	}
	return code
}

// IsValidPermissionAction 判断 action 是否属于闭集。
func IsValidPermissionAction(action string) bool {
	switch action {
	case PermActionList, PermActionCreate, PermActionUpdate, PermActionDelete,
		PermActionExport, PermActionImport, PermActionAssign, PermActionCopy,
		PermActionResetPassword:
		return true
	default:
		return false
	}
}

// IsValidMenuType 判断 t 是否为受支持的菜单类型。
func IsValidMenuType(t string) bool {
	switch t {
	case MenuTypeCatalog, MenuTypeMenu, MenuTypeButton, MenuTypeEmbedded, MenuTypeLink:
		return true
	default:
		return false
	}
}
