package middleware

import (
	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
)

// RequestIDHeader 会回写给客户端，并写入日志。
const RequestIDHeader = "X-Request-ID"

// RequestIDMiddleware 为每个请求分配关联 ID；若网关已提供入站请求头，则复用
// 该值。
func RequestIDMiddleware() gin.HandlerFunc {
	return func(c *gin.Context) {
		id := c.GetHeader(RequestIDHeader)
		if id == "" {
			id = uuid.NewString()
		}
		c.Set(ContextKeyRequestID, id)
		c.Header(RequestIDHeader, id)
		c.Next()
	}
}
