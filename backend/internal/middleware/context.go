// Package middleware 汇集横切 HTTP 关注点：请求 ID、结构化访问日志、panic
// 异常恢复、CORS、鉴权、权限校验以及操作审计留痕。
package middleware

import (
	"github.com/gin-gonic/gin"
)

// 用于向接口处理发布单次请求上下文值的键。
const (
	ContextKeyRequestID = "request_id"
	ContextKeyPrincipal = "principal"
)

// Principal 是当前请求已认证的调用方。它在鉴权中间件中解析一次，之后只读。
type Principal struct {
	UserID      int64
	Username    string
	SessionID   string
	Roles       []string
	Permissions []string
	SuperAdmin  bool
}

// Can 报告调用方是否持有指定权限码。
func (p *Principal) Can(code string) bool {
	if p == nil {
		return false
	}
	if p.SuperAdmin {
		return true
	}
	for _, permission := range p.Permissions {
		if permission == code {
			return true
		}
	}
	return false
}

// CurrentPrincipal 返回鉴权中间件写入的调用方信息。
func CurrentPrincipal(c *gin.Context) (*Principal, bool) {
	value, ok := c.Get(ContextKeyPrincipal)
	if !ok {
		return nil, false
	}
	principal, ok := value.(*Principal)
	return principal, ok
}

// RequestID 返回当前请求的关联 ID。
func RequestID(c *gin.Context) string {
	return c.GetString(ContextKeyRequestID)
}
