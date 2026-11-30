package router

import (
	"github.com/gin-gonic/gin"

	"github.com/nightelforc/base-admin-core/backend/internal/middleware"
	"github.com/nightelforc/base-admin-core/backend/internal/model"
)

// registerMenus 注册菜单管理接口。菜单是权限点的载体，
// 因此它的写操作单独成码，避免"能看菜单树"被当作"能改权限结构"。
func registerMenus(secured *gin.RouterGroup, deps Dependencies) {
	menus := secured.Group("/menus")
	{
		menus.GET("/tree", middleware.RequirePermission(model.PermMenuList), deps.Handler.MenuTree)
		menus.POST("", middleware.RequirePermission(model.PermMenuCreate), deps.Handler.CreateMenu)
		menus.PUT("/:id", middleware.RequirePermission(model.PermMenuUpdate), deps.Handler.UpdateMenu)
		menus.DELETE("/:id", middleware.RequirePermission(model.PermMenuDelete), deps.Handler.DeleteMenu)
	}
}
