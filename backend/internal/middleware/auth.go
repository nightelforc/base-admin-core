package middleware

import (
	"strings"

	"github.com/gin-gonic/gin"

	"github.com/nightelforc/base-admin-core/backend/internal/repository"
	"github.com/nightelforc/base-admin-core/backend/pkg/apperr"
	"github.com/nightelforc/base-admin-core/backend/pkg/jwt"
	"github.com/nightelforc/base-admin-core/backend/pkg/response"
	"github.com/nightelforc/base-admin-core/backend/pkg/session"
)

// Authenticator 把请求携带的 bearer 令牌解析为 Principal。
type Authenticator struct {
	tokens   *jwt.Manager
	sessions *session.Store
	users    *repository.UserRepository
}

// NewAuthenticator 装配令牌、会话与账号查询。
func NewAuthenticator(tokens *jwt.Manager, sessions *session.Store, users *repository.UserRepository) *Authenticator {
	return &Authenticator{tokens: tokens, sessions: sessions, users: users}
}

// Middleware 拒绝未认证的请求，并把 Principal 写入上下文。
//
// 判权链路（任何一步失败都立即中止）：
//  1. 解析 bearer 令牌；
//  2. 用令牌里的会话 ID 查 Redis，会话不存在即视为已登出；
//  3. 校验会话与令牌属于同一账号；
//  4. 查账号，确认仍然存在且处于启用状态；
//  5. 查角色，命中 super_admin 就短路，不再查权限码；
//  6. 否则查权限码集合，交给 RequirePermission 逐接口判断。
//
// 会话记录才是权威来源，而不是令牌：会话被撤销（退出登录、修改密码、账号被
// 禁用）后，即使令牌签名仍然有效，也会立即失效。
func (a *Authenticator) Middleware() gin.HandlerFunc {
	return func(c *gin.Context) {
		token, ok := bearerToken(c)
		if !ok {
			response.Fail(c, apperr.ErrUnauthorized)
			c.Abort()
			return
		}

		claims, err := a.tokens.Parse(token, jwt.TypeAccess)
		if err != nil {
			response.Fail(c, err)
			c.Abort()
			return
		}

		session, err := a.sessions.Get(c.Request.Context(), claims.SessionID)
		if err != nil {
			if apperr.Is(err, apperr.ErrUnauthorized) {
				response.Fail(c, apperr.ErrTokenInvalid.WithMessage("登录状态已失效，请重新登录"))
			} else {
				// Redis 故障不是"会话失效"：交给响应层按 500 记录，避免全站被误判为登出。
				response.Fail(c, err)
			}
			c.Abort()
			return
		}
		if session.UserID != claims.UserID {
			response.Fail(c, apperr.ErrTokenInvalid)
			c.Abort()
			return
		}

		user, err := a.users.FindByID(c.Request.Context(), claims.UserID)
		if err != nil {
			// 账号已被删除（软删）时，令牌不能再当作"已禁用"处理：
			// 返回 401 让前端走重新登录，而不是提示一条会让人误解的禁用文案。
			if apperr.Is(err, apperr.ErrUserNotFound) {
				response.Fail(c, apperr.ErrTokenInvalid.WithMessage("账号不存在或已被删除，请重新登录"))
			} else {
				response.Fail(c, err)
			}
			c.Abort()
			return
		}
		if !user.IsEnabled() {
			response.Fail(c, apperr.ErrAccountDisabled)
			c.Abort()
			return
		}
		// 会话必须由当前凭据版本签发：改密、重置、停用都会递增版本号，
		// 旧令牌即使签名有效也立即失效（BE-03）。
		if session.AuthVersion != user.AuthVersion {
			response.Fail(c, apperr.ErrTokenInvalid.WithMessage("登录状态已失效，请重新登录"))
			c.Abort()
			return
		}

		principal := &Principal{
			UserID:    user.ID,
			Username:  user.Username,
			SessionID: session.ID,
		}

		roles, err := a.users.RolesOfUser(c.Request.Context(), user.ID)
		if err != nil {
			response.Fail(c, err)
			c.Abort()
			return
		}
		for _, role := range roles {
			principal.Roles = append(principal.Roles, role.Code)
			if role.IsSuperAdmin() {
				principal.SuperAdmin = true
			}
		}

		// 超管短路：不再查权限码，Principal.Can 直接返回 true。
		if !principal.SuperAdmin {
			codes, err := a.users.PermissionCodes(c.Request.Context(), user.ID)
			if err != nil {
				response.Fail(c, err)
				c.Abort()
				return
			}
			principal.Permissions = codes
		}

		c.Set(ContextKeyPrincipal, principal)
		c.Next()
	}
}

func bearerToken(c *gin.Context) (string, bool) {
	header := strings.TrimSpace(c.GetHeader("Authorization"))
	if header == "" {
		return "", false
	}
	const prefix = "bearer "
	if len(header) <= len(prefix) || !strings.EqualFold(header[:len(prefix)], prefix) {
		return "", false
	}
	token := strings.TrimSpace(header[len(prefix):])
	if token == "" {
		return "", false
	}
	return token, true
}

// RequirePermission 在调用方不持有指定权限码时拒绝请求。
//
// 每个写接口都单独挂码；前端的按钮隐藏只是体验，不能替代这里的判断。
func RequirePermission(code string) gin.HandlerFunc {
	return func(c *gin.Context) {
		principal, ok := CurrentPrincipal(c)
		if !ok {
			response.Fail(c, apperr.ErrUnauthorized)
			c.Abort()
			return
		}
		if !principal.Can(code) {
			response.Fail(c, apperr.ErrForbidden.WithMessage("没有权限执行该操作"))
			c.Abort()
			return
		}
		c.Next()
	}
}
