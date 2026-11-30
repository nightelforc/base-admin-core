package router

import (
	"github.com/gin-gonic/gin"

	"github.com/nightelforc/base-admin-core/backend/internal/middleware"
	"github.com/nightelforc/base-admin-core/backend/internal/model"
)

// registerUsers 注册用户管理接口。每个动作各自持有权限码：
// 只给 list 的账号能看列表，但不能新增、修改、删除或重置密码。
func registerUsers(secured *gin.RouterGroup, deps Dependencies) {
	users := secured.Group("/users")
	{
		users.GET("", middleware.RequirePermission(model.PermUserList), deps.Handler.ListUsers)
		users.POST("", middleware.RequirePermission(model.PermUserCreate), deps.Handler.CreateUser)
		users.PUT("/:id", middleware.RequirePermission(model.PermUserUpdate), deps.Handler.UpdateUser)
		users.DELETE("/:id", middleware.RequirePermission(model.PermUserDelete), deps.Handler.DeleteUser)
		users.PUT("/:id/password", middleware.RequirePermission(model.PermUserResetPassword), deps.Handler.ResetUserPassword)
		users.PUT("/:id/status", middleware.RequirePermission(model.PermUserUpdate), deps.Handler.SetUserStatus)
	}
}
