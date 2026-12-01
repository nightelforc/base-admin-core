package repository

import (
	"context"
	"strings"
	"time"

	"gorm.io/gorm"

	"github.com/nightelforc/base-admin-core/backend/internal/model"
	"github.com/nightelforc/base-admin-core/backend/pkg/apperr"
)

// RoleRepository 负责角色及其菜单授权的持久化。
type RoleRepository struct {
	Base
}

// NewRoleRepository 构建角色仓储。
func NewRoleRepository(base Base) *RoleRepository { return &RoleRepository{Base: base} }

// RoleFilter 收窄角色列表的查询条件。
type RoleFilter struct {
	Keyword string
	Status  *int16
	Page    Page
}

// FindByID 按主键加载角色。
func (r *RoleRepository) FindByID(ctx context.Context, id int64) (*model.Role, error) {
	var role model.Role
	if err := r.DB(ctx).First(&role, "id = ?", id).Error; err != nil {
		return nil, translate(err, apperr.ErrRoleNotFound)
	}
	return &role, nil
}

// FindByCode 按稳定标识（code）加载角色。
func (r *RoleRepository) FindByCode(ctx context.Context, code string) (*model.Role, error) {
	var role model.Role
	if err := r.DB(ctx).First(&role, "code = ?", code).Error; err != nil {
		return nil, translate(err, apperr.ErrRoleNotFound)
	}
	return &role, nil
}

// TableExists 判断 roles 表是否已存在。bootstrap 用它来容忍
// 还没跑过 RBAC 迁移的数据库。
func (r *RoleRepository) TableExists(ctx context.Context) (bool, error) {
	var name *string
	if err := r.DB(ctx).Raw("SELECT to_regclass(?)::text", r.Tables().roles).Row().Scan(&name); err != nil {
		return false, apperr.ErrInternal.Wrap(err)
	}
	return name != nil, nil
}

// ExistsByCode 判断 code 是否已被占用，忽略 excludeID。
func (r *RoleRepository) ExistsByCode(ctx context.Context, code string, excludeID int64) (bool, error) {
	q := r.DB(ctx).Model(&model.Role{}).Where("code = ?", code)
	if excludeID > 0 {
		q = q.Where("id <> ?", excludeID)
	}
	var count int64
	if err := q.Count(&count).Error; err != nil {
		return false, apperr.ErrInternal.Wrap(err)
	}
	return count > 0, nil
}

// Create 插入角色。
func (r *RoleRepository) Create(ctx context.Context, role *model.Role) error {
	if err := r.DB(ctx).Create(role).Error; err != nil {
		if isUniqueViolation(err) {
			return apperr.ErrRoleCodeTaken
		}
		return apperr.ErrInternal.Wrap(err)
	}
	return nil
}

// CreateWithMenus 在一个事务里插入角色并写入它的菜单授权。
// 复制角色用它，避免出现"角色已建、授权没写进去"的半成品。
func (r *RoleRepository) CreateWithMenus(ctx context.Context, role *model.Role, menuIDs []int64) error {
	return r.Transaction(ctx, func(tx Base) error {
		if err := tx.DB(ctx).Create(role).Error; err != nil {
			if isUniqueViolation(err) {
				return apperr.ErrRoleCodeTaken
			}
			return apperr.ErrInternal.Wrap(err)
		}
		if len(menuIDs) == 0 {
			return nil
		}
		now := time.Now().UTC()
		links := make([]model.RoleMenu, 0, len(menuIDs))
		for _, menuID := range menuIDs {
			links = append(links, model.RoleMenu{RoleID: role.ID, MenuID: menuID, CreatedAt: now})
		}
		if err := tx.DB(ctx).Create(&links).Error; err != nil {
			return apperr.ErrInternal.Wrap(err)
		}
		return nil
	})
}

// UpdateFields 写入单个角色的指定列。
func (r *RoleRepository) UpdateFields(ctx context.Context, id int64, fields map[string]any) error {
	if len(fields) == 0 {
		return nil
	}
	result := r.DB(ctx).Model(&model.Role{}).Where("id = ?", id).Updates(fields)
	if result.Error != nil {
		if isUniqueViolation(result.Error) {
			return apperr.ErrRoleCodeTaken
		}
		return apperr.ErrInternal.Wrap(result.Error)
	}
	if result.RowsAffected == 0 {
		return apperr.ErrRoleNotFound
	}
	return nil
}

// Delete 在一个事务里软删角色并删除其菜单授权。
func (r *RoleRepository) Delete(ctx context.Context, id int64) error {
	return r.Transaction(ctx, func(tx Base) error {
		if err := tx.DB(ctx).Where("role_id = ?", id).Delete(&model.RoleMenu{}).Error; err != nil {
			return apperr.ErrInternal.Wrap(err)
		}
		result := tx.DB(ctx).Delete(&model.Role{}, id)
		if result.Error != nil {
			return apperr.ErrInternal.Wrap(result.Error)
		}
		if result.RowsAffected == 0 {
			return apperr.ErrRoleNotFound
		}
		return nil
	})
}

// List 返回一页角色和总数。
func (r *RoleRepository) List(ctx context.Context, filter RoleFilter) ([]*model.Role, int64, error) {
	page := filter.Page.Normalize()

	build := func() *gorm.DB {
		// super_admin 是引导账号的身份，不是可运营的角色：
		// 它既不出现在角色列表里，也不出现在可分配下拉里。
		q := r.DB(ctx).Model(&model.Role{}).Where("code <> ?", model.RoleCodeSuperAdmin)
		if keyword := strings.TrimSpace(filter.Keyword); keyword != "" {
			like := "%" + keyword + "%"
			q = q.Where("code ILIKE ? OR name ILIKE ?", like, like)
		}
		if filter.Status != nil {
			q = q.Where("status = ?", *filter.Status)
		}
		return q
	}

	var total int64
	if err := build().Count(&total).Error; err != nil {
		return nil, 0, apperr.ErrInternal.Wrap(err)
	}

	roles := make([]*model.Role, 0, page.Limit)
	if err := build().Order("sort ASC, id ASC").Offset(page.Offset).Limit(page.Limit).Find(&roles).Error; err != nil {
		return nil, 0, apperr.ErrInternal.Wrap(err)
	}
	return roles, total, nil
}

// AllEnabled 返回账号可被分配的角色。super_admin 被排除：
// 只有引导账号持有它，因此它不是可选项。
func (r *RoleRepository) AllEnabled(ctx context.Context) ([]*model.Role, error) {
	roles := make([]*model.Role, 0, 8)
	err := r.DB(ctx).
		Where("status = ? AND code <> ?", model.StatusEnabled, model.RoleCodeSuperAdmin).
		Order("sort ASC, id ASC").
		Find(&roles).Error
	if err != nil {
		return nil, apperr.ErrInternal.Wrap(err)
	}
	return roles, nil
}

// MenuIDsOfRole 返回已授权的菜单 ID。
func (r *RoleRepository) MenuIDsOfRole(ctx context.Context, roleID int64) ([]int64, error) {
	ids := make([]int64, 0, 16)
	err := r.DB(ctx).Table(r.Tables().roleMenus).Where("role_id = ?", roleID).Pluck("menu_id", &ids).Error
	if err != nil {
		return nil, apperr.ErrInternal.Wrap(err)
	}
	return ids, nil
}

// PermissionCodesOfRole 返回角色被授予的去重有效权限码。
// 提权校验用它计算"新增这个角色会额外带来哪些码"。
// 提权校验用它拒绝授出调用者自己没有的码（ADR §9.7）。
func (r *RoleRepository) PermissionCodesOfRole(ctx context.Context, roleID int64) ([]string, error) {
	codes := make([]string, 0, 16)
	err := r.DB(ctx).
		Table(r.Tables().menus+" AS m").
		Select("DISTINCT m.permission").
		Joins("JOIN "+r.Tables().roleMenus+" AS rm ON rm.menu_id = m.id").
		Where("rm.role_id = ?", roleID).
		Where("m.permission <> ''").
		Where("m.status = ?", model.StatusEnabled).
		Where("m.deleted_at IS NULL").
		Pluck("m.permission", &codes).Error
	if err != nil {
		return nil, apperr.ErrInternal.Wrap(err)
	}
	return codes, nil
}

// ReplaceMenus 在一个事务里覆盖式替换角色的菜单授权。
func (r *RoleRepository) ReplaceMenus(ctx context.Context, roleID int64, menuIDs []int64) error {
	return r.Transaction(ctx, func(tx Base) error {
		if err := tx.DB(ctx).Where("role_id = ?", roleID).Delete(&model.RoleMenu{}).Error; err != nil {
			return apperr.ErrInternal.Wrap(err)
		}
		if len(menuIDs) == 0 {
			return nil
		}
		now := time.Now().UTC()
		links := make([]model.RoleMenu, 0, len(menuIDs))
		for _, menuID := range menuIDs {
			links = append(links, model.RoleMenu{RoleID: roleID, MenuID: menuID, CreatedAt: now})
		}
		if err := tx.DB(ctx).Create(&links).Error; err != nil {
			return apperr.ErrInternal.Wrap(err)
		}
		return nil
	})
}

// DeleteRoleMenus 删除角色的全部菜单授权，供 seed 场景使用。
func (r *RoleRepository) DeleteRoleMenus(ctx context.Context, roleID int64) error {
	if err := r.DB(ctx).Where("role_id = ?", roleID).Delete(&model.RoleMenu{}).Error; err != nil {
		return apperr.ErrInternal.Wrap(err)
	}
	return nil
}

// GrantMenus 按 code 只补缺，不碰已有授权，
// seed 用它保持幂等。
func (r *RoleRepository) GrantMenus(ctx context.Context, roleID int64, menuIDs []int64) error {
	if len(menuIDs) == 0 {
		return nil
	}
	existing := make(map[int64]struct{})
	current, err := r.MenuIDsOfRole(ctx, roleID)
	if err != nil {
		return err
	}
	for _, id := range current {
		existing[id] = struct{}{}
	}
	now := time.Now().UTC()
	links := make([]model.RoleMenu, 0, len(menuIDs))
	for _, menuID := range menuIDs {
		if _, ok := existing[menuID]; ok {
			continue
		}
		links = append(links, model.RoleMenu{RoleID: roleID, MenuID: menuID, CreatedAt: now})
	}
	if len(links) == 0 {
		return nil
	}
	if err := r.DB(ctx).Create(&links).Error; err != nil {
		return apperr.ErrInternal.Wrap(err)
	}
	return nil
}

// CountUsers 统计当前持有该角色的账号数。
func (r *RoleRepository) CountUsers(ctx context.Context, roleID int64) (int64, error) {
	var count int64
	if err := r.DB(ctx).Table(r.Tables().userRoles).Where("role_id = ?", roleID).Count(&count).Error; err != nil {
		return 0, apperr.ErrInternal.Wrap(err)
	}
	return count, nil
}

// CodesOfUser 返回账号身上启用中角色的 code。
func (r *RoleRepository) CodesOfUser(ctx context.Context, userID int64) ([]string, error) {
	codes := make([]string, 0, 4)
	err := r.DB(ctx).
		Table(r.Tables().roles+" AS r").
		Select("DISTINCT r.code").
		Joins("JOIN "+r.Tables().userRoles+" AS ur ON ur.role_id = r.id").
		Where("ur.user_id = ?", userID).
		Where("r.deleted_at IS NULL").
		Where("r.status = ?", model.StatusEnabled).
		Pluck("r.code", &codes).Error
	if err != nil {
		return nil, apperr.ErrInternal.Wrap(err)
	}
	return codes, nil
}
