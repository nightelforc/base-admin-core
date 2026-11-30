package router

import (
	"github.com/gin-gonic/gin"

	"github.com/nightelforc/base-admin-core/backend/internal/middleware"
	"github.com/nightelforc/base-admin-core/backend/internal/model"
)

// registerLogs 注册日志查询接口。
//
// 这里把权限码挂在组上：登录日志与操作日志共用 system:log:list，
// 组内没有需要单独授权的动作，再逐条重复声明只会制造噪音。
func registerLogs(secured *gin.RouterGroup, deps Dependencies) {
	logs := secured.Group("/logs", middleware.RequirePermission(model.PermLogList))
	{
		logs.GET("/login", deps.Handler.ListLoginLogs)
		logs.GET("/operation", deps.Handler.ListOperationLogs)
	}
}
