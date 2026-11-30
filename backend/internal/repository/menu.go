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

// ExistsByName 判断路由名是否已被占用，忽略 excludeID。
func (r *MenuRepository) ExistsByName(ctx context.Context, name string, excludeID int64) (bool, error) {
	q := r.DB(ctx).Model(&model.Menu{}).Where("name = ?", name)
	if excludeID > 0 {
		q = q.Where("id <> ?", excludeID)
	}
	var count int64
	if err := q.Count(&count).Error; err != nil {
		return false, apperr.ErrInternal.Wrap(err)
	}
	return count > 0, nil
}

// Create 插入菜单。
func (r *MenuRepository) Create(ctx context.Context, menu *model.Menu) error {
	if err := r.DB(ctx).Create(menu).Error; err != nil {
		if isUniqueViolation(err) {
			return apperr.ErrMenuNameTaken
		}
		return apperr.ErrInternal.Wrap(err)
	}
	return nil
}

// UpdateFields 写入单个菜单的指定列。
func (r *MenuRepository) UpdateFields(ctx context.Context, id int64, fields map[string]any) error {
	if len(fields) == 0 {
		return nil
	}
	result := r.DB(ctx).Model(&model.Menu{}).Where("id = ?", id).Updates(fields)
	if result.Error != nil {
		if isUniqueViolation(result.Error) {
			return apperr.ErrMenuNameTaken
		}
		return apperr.ErrInternal.Wrap(result.Error)
	}
	if result.RowsAffected == 0 {
		return apperr.ErrMenuNotFound
	}
	return nil
}

// Delete 在一个事务里软删菜单并撤销其授权。
func (r *MenuRepository) Delete(ctx context.Context, id int64) error {
	return r.Transaction(ctx, func(tx Base) error {
		if err := tx.DB(ctx).Where("menu_id = ?", id).Delete(&model.RoleMenu{}).Error; err != nil {
			return apperr.ErrInternal.Wrap(err)
		}
		result := tx.DB(ctx).Delete(&model.Menu{}, id)
		if result.Error != nil {
			return apperr.ErrInternal.Wrap(result.Error)
		}
		if result.RowsAffected == 0 {
			return apperr.ErrMenuNotFound
		}
		return nil
	})
}

// CountChildren 统计菜单的直接子节点。软删的子节点也算在内：
// 恢复节点时不能造出孤儿（ADR §9.6）。
func (r *MenuRepository) CountChildren(ctx context.Context, parentID int64) (int64, error) {
	var count int64
	if err := r.DB(ctx).Unscoped().Model(&model.Menu{}).Where("parent_id = ?", parentID).Count(&count).Error; err != nil {
		return 0, apperr.ErrInternal.Wrap(err)
	}
	return count, nil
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

// ListByIDs 用一次查询按主键批量加载菜单。
func (r *MenuRepository) ListByIDs(ctx context.Context, ids []int64) ([]*model.Menu, error) {
	if len(ids) == 0 {
		return nil, nil
	}
	menus := make([]*model.Menu, 0, len(ids))
	if err := r.DB(ctx).Where("id IN ?", ids).Find(&menus).Error; err != nil {
		return nil, apperr.ErrInternal.Wrap(err)
	}
	return menus, nil
}
