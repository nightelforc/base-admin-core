// Package router 装配 HTTP 路由：全局中间件顺序、公开接口、需要登录的分组，
// 以及各业务模块的端点。
//
// 每个业务模块的路由放在同名文件里（users.go、roles.go……），路径、权限码和
// handler 写在一起，审查权限边界时不需要跨文件对照。
package router

import (
	"log/slog"

	"github.com/gin-gonic/gin"
	goredis "github.com/redis/go-redis/v9"
	"gorm.io/gorm"

	"github.com/nightelforc/base-admin-core/backend/internal/config"
	"github.com/nightelforc/base-admin-core/backend/internal/handler"
	"github.com/nightelforc/base-admin-core/backend/internal/middleware"
)

// Dependencies 是路由所需的全部依赖。
type Dependencies struct {
	Config        *config.Config
	Log           *slog.Logger
	DB            *gorm.DB
	Cache         *goredis.Client
	Handler       *handler.Handler
	Authenticator *middleware.Authenticator
	Operations    *middleware.OperationLogger
}

// New 按既定顺序构建 gin 引擎：请求 ID、访问日志、异常恢复、CORS、
// 请求体大小限制，然后是分组内的认证与审计中间件。
func New(deps Dependencies) *gin.Engine {
	gin.SetMode(ginMode(deps.Config.App.Env))
	gin.DefaultWriter = &logWriter{log: deps.Log}
	gin.DefaultErrorWriter = &logWriter{log: deps.Log, errorLevel: true}

	engine := gin.New()
	// 空列表表示「不信任任何代理」，此时 ClientIP() 返回连接来源地址，除非
	// 部署时显式列出自己的负载均衡器。
	_ = engine.SetTrustedProxies(deps.Config.HTTP.TrustedProxies)

	engine.Use(
		middleware.RequestIDMiddleware(),
		middleware.AccessLog(deps.Log),
		middleware.Recovery(),
		middleware.CORS(deps.Config.CORS),
		middleware.BodyLimit(deps.Config.HTTP.MaxBodyBytes),
	)

	registerHealth(engine, deps)

	api := engine.Group("/api/v1")

	// 公开接口：登录与刷新令牌不需要访问令牌。
	registerAuth(api, deps)

	// 以下所有接口都需要有效的访问令牌；审计日志挂在同一组上。
	secured := api.Group("")
	secured.Use(deps.Authenticator.Middleware(), deps.Operations.Middleware())

	// 只要求登录、不要求具体权限码的接口。
	registerSession(secured, deps)
	registerDashboard(secured, deps)

	// 管理接口：每条路由各自声明所需的权限码。
	registerUsers(secured, deps)
	registerRoles(secured, deps)
	registerMenus(secured, deps)
	registerLogs(secured, deps)

	return engine
}

func ginMode(env string) string {
	switch env {
	case config.EnvProduction:
		return gin.ReleaseMode
	case config.EnvTest:
		return gin.TestMode
	default:
		return gin.DebugMode
	}
}

// logWriter 把 gin 自身的诊断输出（路由表、panic）转发到 slog，使进程的
// 每一行输出都以相同格式进入同一个输出端。
type logWriter struct {
	log        *slog.Logger
	errorLevel bool
}

func (w *logWriter) Write(p []byte) (int, error) {
	message := string(p)
	if w.errorLevel {
		w.log.Error(trimNewline(message))
	} else {
		w.log.Debug(trimNewline(message))
	}
	return len(p), nil
}

func trimNewline(value string) string {
	for len(value) > 0 && (value[len(value)-1] == '\n' || value[len(value)-1] == '\r') {
		value = value[:len(value)-1]
	}
	return value
}
