package router

import (
	"github.com/gin-gonic/gin"

	"github.com/nightelforc/base-admin-core/backend/internal/middleware"
	"github.com/nightelforc/base-admin-core/backend/internal/model"
)

// registerRoles 注册角色与授权接口。
//
// 注意 options 用的是用户权限码：它服务于用户表单里的角色下拉，
// 只有用户增改权限的运营才能看到，不需要额外的角色管理权限。
func registerRoles(secured *gin.RouterGroup, deps Dependencies) {
	roles := secured.Group("/roles")
	{
		roles.GET("", middleware.RequirePermission(model.PermRoleList), deps.Handler.ListRoles)
		roles.GET("/options", middleware.RequirePermission(model.PermUserList), deps.Handler.RoleOptions)
		roles.POST("", middleware.RequirePermission(model.PermRoleCreate), deps.Handler.CreateRole)
		roles.POST("/:id/copy", middleware.RequirePermission(model.PermRoleCopy), deps.Handler.CopyRole)
		roles.PUT("/:id", middleware.RequirePermission(model.PermRoleUpdate), deps.Handler.UpdateRole)
		roles.DELETE("/:id", middleware.RequirePermission(model.PermRoleDelete), deps.Handler.DeleteRole)
		roles.GET("/:id/menus", middleware.RequirePermission(model.PermRoleAssign), deps.Handler.RoleMenus)
		roles.PUT("/:id/menus", middleware.RequirePermission(model.PermRoleAssign), deps.Handler.AssignRoleMenus)
	}
}
