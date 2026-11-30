package service

import (
	"context"
	"time"

	"github.com/nightelforc/base-admin-core/backend/internal/repository"
)

// LoginLogItem 是一条认证审计记录。
type LoginLogItem struct {
	ID        int64     `json:"id"`
	UserID    int64     `json:"userId"`
	Username  string    `json:"username"`
	IP        string    `json:"ip"`
	UserAgent string    `json:"userAgent"`
	Success   bool      `json:"success"`
	Message   string    `json:"message"`
	CreatedAt time.Time `json:"createdAt"`
}

// OperationLogItem 是一条写操作请求的审计记录。
type OperationLogItem struct {
	ID          int64     `json:"id"`
	UserID      int64     `json:"userId"`
	Username    string    `json:"username"`
	Method      string    `json:"method"`
	Path        string    `json:"path"`
	IP          string    `json:"ip"`
	UserAgent   string    `json:"userAgent"`
	StatusCode  int       `json:"statusCode"`
	LatencyMS   int64     `json:"latencyMs"`
	RequestBody string    `json:"requestBody"`
	CreatedAt   time.Time `json:"createdAt"`
}

// LogQuery 用于筛选审计列表。
type LogQuery struct {
	Keyword  string
	UserID   int64
	Success  *bool
	From     *time.Time
	To       *time.Time
	Page     int
	PageSize int
}

// LogService 读取认证流程与操作中间件写入的审计记录。
type LogService struct {
	logs *repository.LogRepository
}

// NewLogService 装配审计查询。
func NewLogService(logs *repository.LogRepository) *LogService {
	return &LogService{logs: logs}
}

// ListLogin 返回一页登录尝试记录。
func (s *LogService) ListLogin(ctx context.Context, query LogQuery) ([]LoginLogItem, int64, error) {
	entries, total, err := s.logs.ListLogin(ctx, repository.LogFilter{
		Keyword: query.Keyword,
		UserID:  query.UserID,
		Success: query.Success,
		From:    query.From,
		To:      query.To,
		Page:    repository.Page{Offset: (query.Page - 1) * query.PageSize, Limit: query.PageSize},
	})
	if err != nil {
		return nil, 0, err
	}

	items := make([]LoginLogItem, 0, len(entries))
	for _, entry := range entries {
		items = append(items, LoginLogItem{
			ID:        entry.ID,
			UserID:    entry.UserID,
			Username:  entry.Username,
			IP:        entry.IP,
			UserAgent: entry.UserAgent,
			Success:   entry.Success,
			Message:   entry.Message,
			CreatedAt: entry.CreatedAt,
		})
	}
	return items, total, nil
}

// ListOperation 返回一页写操作 API 调用记录。
func (s *LogService) ListOperation(ctx context.Context, query LogQuery) ([]OperationLogItem, int64, error) {
	entries, total, err := s.logs.ListOperation(ctx, repository.LogFilter{
		Keyword: query.Keyword,
		UserID:  query.UserID,
		Success: query.Success,
		From:    query.From,
		To:      query.To,
		Page:    repository.Page{Offset: (query.Page - 1) * query.PageSize, Limit: query.PageSize},
	})
	if err != nil {
		return nil, 0, err
	}

	items := make([]OperationLogItem, 0, len(entries))
	for _, entry := range entries {
		items = append(items, OperationLogItem{
			ID:          entry.ID,
			UserID:      entry.UserID,
			Username:    entry.Username,
			Method:      entry.Method,
			Path:        entry.Path,
			IP:          entry.IP,
			UserAgent:   entry.UserAgent,
			StatusCode:  entry.StatusCode,
			LatencyMS:   entry.LatencyMS,
			RequestBody: entry.RequestBody,
			CreatedAt:   entry.CreatedAt,
		})
	}
	return items, total, nil
}
