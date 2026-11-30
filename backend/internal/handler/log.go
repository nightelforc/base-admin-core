package handler

import (
	"time"

	"github.com/gin-gonic/gin"

	"github.com/nightelforc/base-admin-core/backend/internal/service"
	"github.com/nightelforc/base-admin-core/backend/pkg/apperr"
	"github.com/nightelforc/base-admin-core/backend/pkg/response"
)

// logQuery 根据请求的查询参数构造日志筛选条件。
func (h *Handler) logQuery(c *gin.Context) (service.LogQuery, error) {
	page, pageSize := pagination(c)

	query := service.LogQuery{
		Keyword:  c.Query("keyword"),
		Page:     page,
		PageSize: pageSize,
	}

	if raw := c.Query("userId"); raw != "" {
		userID, err := parseID(raw)
		if err != nil {
			return query, err
		}
		query.UserID = userID
	}

	if raw := c.Query("success"); raw == "0" {
		failed := false
		query.Success = &failed
	} else if raw == "1" {
		succeeded := true
		query.Success = &succeeded
	}

	if raw := c.Query("from"); raw != "" {
		from, err := parseDate(raw)
		if err != nil {
			return query, err
		}
		query.From = &from
	}
	if raw := c.Query("to"); raw != "" {
		to, err := parseDate(raw)
		if err != nil {
			return query, err
		}
		query.To = &to
	}

	return query, nil
}

// ListLoginLogs 分页返回登录鉴权记录。
func (h *Handler) ListLoginLogs(c *gin.Context) {
	query, err := h.logQuery(c)
	if err != nil {
		response.Fail(c, err)
		return
	}

	items, total, err := h.Logs.ListLogin(c.Request.Context(), query)
	if err != nil {
		response.Fail(c, err)
		return
	}
	response.OK(c, response.NewPage(items, total, query.Page, query.PageSize))
}

// ListOperationLogs 分页返回已审计的接口调用记录。
func (h *Handler) ListOperationLogs(c *gin.Context) {
	query, err := h.logQuery(c)
	if err != nil {
		response.Fail(c, err)
		return
	}

	items, total, err := h.Logs.ListOperation(c.Request.Context(), query)
	if err != nil {
		response.Fail(c, err)
		return
	}
	response.OK(c, response.NewPage(items, total, query.Page, query.PageSize))
}

// DashboardOverview 返回控制台的统计计数与七日趋势。
func (h *Handler) DashboardOverview(c *gin.Context) {
	overview, err := h.Dashboard.Overview(c.Request.Context())
	if err != nil {
		response.Fail(c, err)
		return
	}
	response.OK(c, overview)
}

// parseDate 接受 RFC3339 或纯日期格式，按本地时区解析，使只精确到日的筛选
// 符合运维人员的直觉。
func parseDate(raw string) (time.Time, error) {
	if parsed, err := time.Parse(time.RFC3339, raw); err == nil {
		return parsed, nil
	}
	if parsed, err := time.Parse("2006-01-02", raw); err == nil {
		return parsed, nil
	}
	return time.Time{}, apperr.ErrInvalidParams.WithMessage("日期格式不正确，应为 2006-01-02 或 RFC3339")
}
