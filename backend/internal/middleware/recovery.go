package middleware

import (
	"net/http"
	"runtime/debug"

	"github.com/gin-gonic/gin"

	"github.com/nightelforc/base-admin-core/backend/pkg/apperr"
	"github.com/nightelforc/base-admin-core/backend/pkg/logger"
	"github.com/nightelforc/base-admin-core/backend/pkg/response"
)

// Recovery 把 panic 转换成记录日志的 500 响应信封，而不是直接断开连接，
// 从而使审计中间件仍能记录该请求。panic 信息经由 AccessLog 安装的请求级
// 日志器输出，因此与访问日志行携带相同的 request_id。
func Recovery() gin.HandlerFunc {
	return func(c *gin.Context) {
		defer func() {
			recovered := recover()
			if recovered == nil {
				return
			}
			logger.From(c.Request.Context()).Error("panic recovered",
				"panic", recovered,
				"method", c.Request.Method,
				"path", c.Request.URL.Path,
				"stack", string(debug.Stack()),
			)
			if c.Writer.Written() {
				c.Abort()
				return
			}
			c.AbortWithStatusJSON(http.StatusInternalServerError, response.Envelope{
				Code:    apperr.ErrInternal.Code,
				Message: "服务器内部错误",
			})
		}()

		c.Next()
	}
}
