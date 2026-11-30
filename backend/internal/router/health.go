package router

import (
	"github.com/gin-gonic/gin"

	"github.com/nightelforc/base-admin-core/backend/internal/handler"
	"github.com/nightelforc/base-admin-core/backend/pkg/redis"
)

// registerHealth 注册存活与就绪探针。就绪检查同时覆盖数据库与 Redis，
// 部署时可以直接用 /readyz 决定是否把流量摘走。
func registerHealth(engine *gin.Engine, deps Dependencies) {
	engine.GET("/healthz", deps.Handler.Health)
	engine.GET("/readyz", handler.Readiness(deps.DB, redis.NewHealthChecker(deps.Cache)))
}
