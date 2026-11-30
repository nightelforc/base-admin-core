package repository

import (
	"context"
	"time"

	"github.com/nightelforc/base-admin-core/backend/internal/model"
)

// Count 返回账号数量（不含软删除行）。
func (r *UserRepository) Count(ctx context.Context) (int64, error) {
	var total int64
	if err := r.DB(ctx).Model(&model.User{}).Count(&total).Error; err != nil {
		return 0, translate(err, nil)
	}
	return total, nil
}

// CountByStatus 返回启用或禁用的账号数量。
func (r *UserRepository) CountByStatus(ctx context.Context, status int16) (int64, error) {
	var total int64
	if err := r.DB(ctx).Model(&model.User{}).Where("status = ?", status).Count(&total).Error; err != nil {
		return 0, translate(err, nil)
	}
	return total, nil
}

// CountEnabledByRoleID 统计持有指定角色的启用账号数。它支撑
// “绝不移除最后一个超级管理员”这一不变式。
func (r *UserRepository) CountEnabledByRoleID(ctx context.Context, roleID int64) (int64, error) {
	var total int64
	err := r.DB(ctx).
		Table(r.Tables().users+" AS u").
		Joins("JOIN "+r.Tables().userRoles+" AS ur ON ur.user_id = u.id").
		Where("ur.role_id = ? AND u.status = ? AND u.deleted_at IS NULL", roleID, model.StatusEnabled).
		Count(&total).Error
	if err != nil {
		return 0, translate(err, nil)
	}
	return total, nil
}

// Count 返回角色数量。
func (r *RoleRepository) Count(ctx context.Context) (int64, error) {
	var total int64
	if err := r.DB(ctx).Model(&model.Role{}).Count(&total).Error; err != nil {
		return 0, translate(err, nil)
	}
	return total, nil
}

// Count 返回菜单条目数量（含按钮）。
func (r *MenuRepository) Count(ctx context.Context) (int64, error) {
	var total int64
	if err := r.DB(ctx).Model(&model.Menu{}).Count(&total).Error; err != nil {
		return 0, translate(err, nil)
	}
	return total, nil
}

// AllPermissionCodes 列出权限目录中所有不重复的权限码。
// 超级管理员拿到的是它，而不是逐条枚举的授权。
func (r *MenuRepository) AllPermissionCodes(ctx context.Context) ([]string, error) {
	codes := make([]string, 0, 32)
	err := r.DB(ctx).
		Model(&model.Menu{}).
		Where("permission <> '' AND status = ?", model.StatusEnabled).
		Distinct("permission").
		Order("permission ASC").
		Pluck("permission", &codes).Error
	if err != nil {
		return nil, translate(err, nil)
	}
	return codes, nil
}

// TrendPoint 是登录活跃度序列中的一天。
type TrendPoint struct {
	Date    string `gorm:"column:date" json:"date"`
	Total   int64  `gorm:"column:total" json:"total"`
	Success int64  `gorm:"column:success" json:"success"`
	Failed  int64  `gorm:"column:failed" json:"failed"`
}

// LoginTrend 按天聚合给定时刻以来的登录尝试。
func (r *LogRepository) LoginTrend(ctx context.Context, since time.Time) ([]TrendPoint, error) {
	points := make([]TrendPoint, 0, 7)
	err := r.DB(ctx).
		Table(r.Tables().loginLogs).
		Select(`to_char(created_at AT TIME ZONE 'UTC', 'YYYY-MM-DD') AS date,
			COUNT(*) AS total,
			COUNT(*) FILTER (WHERE success) AS success,
			COUNT(*) FILTER (WHERE NOT success) AS failed`).
		Where("created_at >= ?", since).
		Group("date").
		Order("date ASC").
		Scan(&points).Error
	if err != nil {
		return nil, translate(err, nil)
	}
	return points, nil
}
