// Package model contains the persistence models of the application.
//
// Naming note: no model implements gorm's Tabler interface. Table names are
// produced by GORM's naming strategy, which prepends the configurable
// DB_TABLE_PREFIX, so a deployment can namespace every table it owns (default
// `base_`) inside a shared schema.
package model

import "regexp"

// Record status values shared by users, roles and menus.
const (
	StatusDisabled int16 = 0
	StatusEnabled  int16 = 1
)

// Built-in role codes. super_admin is matched by code at authentication time,
// is the only role the seeder creates, and is never listed by the role APIs:
// operators create every other role themselves.
const (
	RoleCodeSuperAdmin = "super_admin"
)

// Menu type values. The type drives how the frontend renders the record.
const (
	MenuTypeCatalog  = "catalog"  // layout grouping node (component: BasicLayout)
	MenuTypeMenu     = "menu"     // regular page inside the layout
	MenuTypeButton   = "button"   // permission-only node, never routed
	MenuTypeEmbedded = "embedded" // page rendered inside an iframe (component: IFrameView)
	MenuTypeLink     = "link"     // external link opened in a new tab
)

// Permission codes checked by the API layer. The database stores the same
// strings on button menus, so a role granted the button also gets the API
// permission.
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

	PermMenuList   = "system:menu:list"
	PermMenuCreate = "system:menu:create"
	PermMenuUpdate = "system:menu:update"
	PermMenuDelete = "system:menu:delete"

	PermLogList   = "system:log:list"
	PermLogExport = "system:log:export"
)

// Permission actions are a closed set: menu structure names them, and
// authorisation UIs let operators pick from them instead of typing free text.
const (
	PermActionList          = "list"
	PermActionCreate        = "create"
	PermActionUpdate        = "update"
	PermActionDelete        = "delete"
	PermActionExport        = "export"
	PermActionImport        = "import"
	PermActionAssign        = "assign"
	PermActionResetPassword = "reset-password"
)

// permissionCodePattern matches `{domain}:{resource}:{action}` in lower case.
// Hyphens are allowed inside every segment (for example reset-password).
var permissionCodePattern = regexp.MustCompile(`^[a-z][a-z0-9-]{0,31}:[a-z][a-z0-9-]{0,31}:[a-z][a-z0-9-]{0,31}$`)

// IsValidPermissionCode reports whether code matches the permission code format.
func IsValidPermissionCode(code string) bool {
	return permissionCodePattern.MatchString(code)
}

// PermissionAction returns the action segment of a permission code.
func PermissionAction(code string) string {
	for i := len(code) - 1; i >= 0; i-- {
		if code[i] == ':' {
			return code[i+1:]
		}
	}
	return code
}

// IsValidPermissionAction reports whether action is part of the closed set.
func IsValidPermissionAction(action string) bool {
	switch action {
	case PermActionList, PermActionCreate, PermActionUpdate, PermActionDelete,
		PermActionExport, PermActionImport, PermActionAssign, PermActionResetPassword:
		return true
	default:
		return false
	}
}

// IsValidMenuType reports whether t is a supported menu type.
func IsValidMenuType(t string) bool {
	switch t {
	case MenuTypeCatalog, MenuTypeMenu, MenuTypeButton, MenuTypeEmbedded, MenuTypeLink:
		return true
	default:
		return false
	}
}
