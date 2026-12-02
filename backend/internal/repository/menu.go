package repository

import (
	"context"

	"github.com/nightelforc/base-admin-core/backend/internal/model"
	"github.com/nightelforc/base-admin-core/backend/pkg/apperr"
)

// MenuRepository 负责导航树及其权限节点的持久化。
type MenuRepository struct {
	Base
}

// NewMenuRepository 构建菜单仓储。
func NewMenuRepository(base Base) *MenuRepository { return &MenuRepository{Base: base} }

// ListAll 返回全部菜单，顺序已按建树要求排好。
func (r *MenuRepository) ListAll(ctx context.Context) ([]*model.Menu, error) {
	menus := make([]*model.Menu, 0, 32)
	err := r.DB(ctx).Order("parent_id ASC, sort ASC, id ASC").Find(&menus).Error
	if err != nil {
		return nil, apperr.ErrInternal.Wrap(err)
	}
	return menus, nil
}

// ListForUser 返回账号通过角色获得且处于启用状态的菜单。
// 同样要 JOIN roles 过滤状态：停用的角色不能再撑起菜单树。
func (r *MenuRepository) ListForUser(ctx context.Context, userID int64) ([]*model.Menu, error) {
	menus := make([]*model.Menu, 0, 32)
	err := r.DB(ctx).
		Table(r.Tables().menus+" AS m").
		Select("DISTINCT m.*").
		Joins("JOIN "+r.Tables().roleMenus+" AS rm ON rm.menu_id = m.id").
		Joins("JOIN "+r.Tables().roles+" AS r ON r.id = rm.role_id AND r.status = ? AND r.deleted_at IS NULL", model.StatusEnabled).
		Joins("JOIN "+r.Tables().userRoles+" AS ur ON ur.role_id = rm.role_id").
		Where("ur.user_id = ?", userID).
		Where("m.status = ?", model.StatusEnabled).
		Where("m.deleted_at IS NULL").
		Order("m.parent_id ASC, m.sort ASC, m.id ASC").
		Scan(&menus).Error
	if err != nil {
		return nil, apperr.ErrInternal.Wrap(err)
	}
	return menus, nil
}

// FindByID 按主键加载菜单。
func (r *MenuRepository) FindByID(ctx context.Context, id int64) (*model.Menu, error) {
	var menu model.Menu
	if err := r.DB(ctx).First(&menu, "id = ?", id).Error; err != nil {
		return nil, translate(err, apperr.ErrMenuNotFound)
	}
	return &menu, nil
}

// UpdateFields 写入单个菜单的指定列。
func (r *MenuRepository) UpdateFields(ctx context.Context, id int64, fields map[string]any) error {
	if len(fields) == 0 {
		return nil
	}
	result := r.DB(ctx).Model(&model.Menu{}).Where("id = ?", id).Updates(fields)
	if result.Error != nil {
		return apperr.ErrInternal.Wrap(result.Error)
	}
	if result.RowsAffected == 0 {
		return apperr.ErrMenuNotFound
	}
	return nil
}

// AllIDs 返回全部未删除菜单的 ID，顺序稳定。它支撑超管看到的
// 只读全选结果（ADR §10）。
func (r *MenuRepository) AllIDs(ctx context.Context) ([]int64, error) {
	ids := make([]int64, 0, 32)
	if err := r.DB(ctx).Model(&model.Menu{}).Order("id ASC").Pluck("id", &ids).Error; err != nil {
		return nil, apperr.ErrInternal.Wrap(err)
	}
	return ids, nil
}
