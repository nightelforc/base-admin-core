// Package handler 把 HTTP 请求适配到 service 调用，只负责请求绑定与响应整形，
// 不写 SQL，也不放业务规则。
package handler

import (
	"log/slog"
	"strconv"

	"github.com/gin-gonic/gin"

	"github.com/nightelforc/base-admin-core/backend/internal/middleware"
	"github.com/nightelforc/base-admin-core/backend/internal/service"
	"github.com/nightelforc/base-admin-core/backend/pkg/apperr"
)

// Handler 汇总应用的 HTTP 端点。
type Handler struct {
	Auth      *service.AuthService
	Users     *service.UserService
	Roles     *service.RoleService
	Menus     *service.MenuService
	Logs      *service.LogService
	Dashboard *service.DashboardService
	Log       *slog.Logger
}

// New 构建 handler 集合。
func New(
	auth *service.AuthService,
	users *service.UserService,
	roles *service.RoleService,
	menus *service.MenuService,
	logs *service.LogService,
	dashboard *service.DashboardService,
	log *slog.Logger,
) *Handler {
	return &Handler{
		Auth:      auth,
		Users:     users,
		Roles:     roles,
		Menus:     menus,
		Logs:      logs,
		Dashboard: dashboard,
		Log:       log,
	}
}

// idParam 解析路径参数 ":id"。
func idParam(c *gin.Context) (int64, error) {
	return parseID(c.Param("id"))
}

// parseID 把十进制字符串转成正整数标识。
func parseID(raw string) (int64, error) {
	id, err := strconv.ParseInt(raw, 10, 64)
	if err != nil || id <= 0 {
		return 0, apperr.ErrInvalidParams.WithMessage("无效的资源标识")
	}
	return id, nil
}

// pagination 读取 page/pageSize，并兜底到安全默认值。
func pagination(c *gin.Context) (int, int) {
	page, _ := strconv.Atoi(c.DefaultQuery("page", "1"))
	if page <= 0 {
		page = 1
	}
	pageSize, _ := strconv.Atoi(c.DefaultQuery("pageSize", "20"))
	if pageSize <= 0 {
		pageSize = 20
	}
	if pageSize > 200 {
		pageSize = 200
	}
	return page, pageSize
}

// statusFilter 读取可选的 ?status=0|1 过滤条件。
func statusFilter(c *gin.Context) *int16 {
	raw := c.Query("status")
	if raw == "" {
		return nil
	}
	value, err := strconv.Atoi(raw)
	if err != nil {
		return nil
	}
	status := int16(value)
	return &status
}

// actor 返回已认证的调用者；能进到这里说明路由层已保证登录。
func actor(c *gin.Context) (*middleware.Principal, error) {
	principal, ok := middleware.CurrentPrincipal(c)
	if !ok {
		return nil, apperr.ErrUnauthorized
	}
	return principal, nil
}

// serviceActor 把已认证调用者转成 service 层的 Actor，
// 供需要判断调用者权限的用例使用。
func serviceActor(c *gin.Context) (service.Actor, error) {
	principal, err := actor(c)
	if err != nil {
		return service.Actor{}, err
	}
	return service.Actor{
		UserID:      principal.UserID,
		SuperAdmin:  principal.SuperAdmin,
		Permissions: principal.Permissions,
	}, nil
}
