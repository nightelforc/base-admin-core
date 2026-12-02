package router

import (
	"github.com/gin-gonic/gin"

	"github.com/nightelforc/base-admin-core/backend/internal/middleware"
	"github.com/nightelforc/base-admin-core/backend/internal/model"
)

// registerMenus 注册菜单接口。菜单结构（有哪些节点、节点发什么权限码）
// 由 seed 和代码维护，页面后台上只保留两个操作：看菜单树、调整展示。
// 没有新增、删除、改码接口，因此不存在"改菜单行即改授权"的入口。
func registerMenus(secured *gin.RouterGroup, deps Dependencies) {
	menus := secured.Group("/menus")
	{
		menus.GET("/tree", middleware.RequirePermission(model.PermMenuList), deps.Handler.MenuTree)
		menus.PUT("/:id", middleware.RequirePermission(model.PermMenuUpdate), deps.Handler.UpdateMenu)
	}
}
