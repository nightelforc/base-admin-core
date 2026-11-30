package router

import "github.com/gin-gonic/gin"

// registerAuth 注册公开的认证接口。登录与刷新只依赖凭据本身，
// 因此挂在 api 组上，不经过 Authenticator。
func registerAuth(api *gin.RouterGroup, deps Dependencies) {
	api.POST("/auth/login", deps.Handler.Login)
	api.POST("/auth/refresh", deps.Handler.Refresh)
}

// registerSession 注册只要求登录、不要求具体权限码的接口：
// 查看/修改自己的资料、退出、取自己的权限码与菜单，普通账号都必须能调用。
func registerSession(secured *gin.RouterGroup, deps Dependencies) {
	secured.POST("/auth/logout", deps.Handler.Logout)
	secured.GET("/auth/profile", deps.Handler.Profile)
	secured.PUT("/auth/profile", deps.Handler.UpdateProfile)
	secured.PUT("/auth/password", deps.Handler.ChangePassword)
	secured.GET("/auth/codes", deps.Handler.AccessCodes)
	secured.GET("/auth/menus", deps.Handler.RouteMenus)
}
