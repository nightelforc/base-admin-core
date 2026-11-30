package router

import "github.com/gin-gonic/gin"

// registerDashboard 注册工作台概览。它是登录后的落地页，
// 所有登录账号都可访问，因此只做认证、不设权限码。
func registerDashboard(secured *gin.RouterGroup, deps Dependencies) {
	secured.GET("/dashboard/overview", deps.Handler.DashboardOverview)
}
