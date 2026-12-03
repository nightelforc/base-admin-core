package repository

import (
	"context"
	"strings"
	"time"

	"gorm.io/gorm"

	"github.com/nightelforc/base-admin-core/backend/internal/model"
	"github.com/nightelforc/base-admin-core/backend/pkg/apperr"
)

// UserRepository 负责管理员账号及其角色分配的持久化。
type UserRepository struct {
	Base
}

// NewUserRepository 构建用户仓储。
func NewUserRepository(base Base) *UserRepository { return &UserRepository{Base: base} }

// UserFilter 收窄用户列表的查询条件。
type UserFilter struct {
	Keyword string
	Status  *int16
	RoleID  int64
	Page    Page
}

// FindByID 按主键加载账号。
func (r *UserRepository) FindByID(ctx context.Context, id int64) (*model.User, error) {
	var user model.User
	err := r.DB(ctx).First(&user, "id = ?", id).Error
	if err != nil {
		return nil, translate(err, apperr.ErrUserNotFound)
	}
	return &user, nil
}

// FindByUsername 按登录名加载账号。
func (r *UserRepository) FindByUsername(ctx context.Context, username string) (*model.User, error) {
	var user model.User
	err := r.DB(ctx).First(&user, "username = ?", username).Error
	if err != nil {
		return nil, translate(err, apperr.ErrUserNotFound)
	}
	return &user, nil
}

// ExistsByUsername 判断登录名是否已被占用，忽略 excludeID。
func (r *UserRepository) ExistsByUsername(ctx context.Context, username string, excludeID int64) (bool, error) {
	q := r.DB(ctx).Model(&model.User{}).Where("username = ?", username)
	if excludeID > 0 {
		q = q.Where("id <> ?", excludeID)
	}
	var count int64
	if err := q.Count(&count).Error; err != nil {
		return false, apperr.ErrInternal.Wrap(err)
	}
	return count > 0, nil
}

// Create 插入账号。
func (r *UserRepository) Create(ctx context.Context, user *model.User) error {
	return createUser(ctx, r.Base, user)
}

// CreateWithRoles 在一个事务里创建账号并写入角色分配。
// 两者必须一起可见：角色写入失败时，账号不能残留。
func (r *UserRepository) CreateWithRoles(ctx context.Context, user *model.User, roleIDs []int64) error {
	return r.Transaction(ctx, func(tx Base) error {
		if err := createUser(ctx, tx, user); err != nil {
			return err
		}
		return replaceRoles(ctx, tx, user.ID, roleIDs)
	})
}

// UpdateFields 写入单个账号的指定列。
func (r *UserRepository) UpdateFields(ctx context.Context, id int64, fields map[string]any) error {
	return updateFields(ctx, r.Base, id, fields)
}

// CompareAndSwapPasswordHash 仅当账号当前摘要仍为 oldHash 时写入 newHash。
//
// 登录成功后的透明 rehash 必须走这个条件更新：如果期间密码已被重置/修改，
// 条件不成立、返回 false，调用者应放弃本次登录，而不是用旧密码的新摘要
// 把刚写入的新密码覆盖掉（BE-03）。
func (r *UserRepository) CompareAndSwapPasswordHash(ctx context.Context, id int64, oldHash, newHash string) (bool, error) {
	result := r.DB(ctx).Model(&model.User{}).
		Where("id = ? AND password_hash = ?", id, oldHash).
		Update("password_hash", newHash)
	if result.Error != nil {
		return false, apperr.ErrInternal.Wrap(result.Error)
	}
	return result.RowsAffected > 0, nil
}

// UpdatePassword 写入新密码摘要，并在同一条 UPDATE 中递增凭据版本号。
//
// 版本号递增会让该账号已签发的会话在下次鉴权/刷新时失效；与密码写在同一条
// 语句里，避免"密码已换、会话仍然有效"的中间窗口（BE-03）。
func (r *UserRepository) UpdatePassword(ctx context.Context, id int64, hash string) error {
	result := r.DB(ctx).Model(&model.User{}).
		Where("id = ?", id).
		Updates(map[string]any{
			"password_hash": hash,
			"auth_version":  gorm.Expr("auth_version + 1"),
		})
	if result.Error != nil {
		return apperr.ErrInternal.Wrap(result.Error)
	}
	if result.RowsAffected == 0 {
		return apperr.ErrUserNotFound
	}
	return nil
}

// UpdateWithRoles 在一个事务里更新账号资料并覆盖角色分配。
// 任一步失败都整体回滚，避免资料已改而角色未变。
func (r *UserRepository) UpdateWithRoles(ctx context.Context, id int64, fields map[string]any, roleIDs []int64) error {
	return r.Transaction(ctx, func(tx Base) error {
		if err := updateFields(ctx, tx, id, fields); err != nil {
			return err
		}
		return replaceRoles(ctx, tx, id, roleIDs)
	})
}

func createUser(ctx context.Context, base Base, user *model.User) error {
	if err := base.DB(ctx).Create(user).Error; err != nil {
		if isUniqueViolation(err) {
			return apperr.ErrUsernameTaken
		}
		return apperr.ErrInternal.Wrap(err)
	}
	return nil
}

func updateFields(ctx context.Context, base Base, id int64, fields map[string]any) error {
	if len(fields) == 0 {
		return nil
	}
	result := base.DB(ctx).Model(&model.User{}).Where("id = ?", id).Updates(fields)
	if result.Error != nil {
		if isUniqueViolation(result.Error) {
			return apperr.ErrUsernameTaken
		}
		return apperr.ErrInternal.Wrap(result.Error)
	}
	if result.RowsAffected == 0 {
		return apperr.ErrUserNotFound
	}
	return nil
}

// Delete 软删账号并删除其角色分配。
func (r *UserRepository) Delete(ctx context.Context, id int64) error {
	return r.Transaction(ctx, func(tx Base) error {
		if err := tx.DB(ctx).Where("user_id = ?", id).Delete(&model.UserRole{}).Error; err != nil {
			return apperr.ErrInternal.Wrap(err)
		}
		result := tx.DB(ctx).Delete(&model.User{}, id)
		if result.Error != nil {
			return apperr.ErrInternal.Wrap(result.Error)
		}
		if result.RowsAffected == 0 {
			return apperr.ErrUserNotFound
		}
		return nil
	})
}

// List 返回一页账号和总数。
func (r *UserRepository) List(ctx context.Context, filter UserFilter) ([]*model.User, int64, error) {
	page := filter.Page.Normalize()

	build := func() *gorm.DB {
		q := r.DB(ctx).Model(&model.User{})
		if keyword := strings.TrimSpace(filter.Keyword); keyword != "" {
			like := "%" + keyword + "%"
			q = q.Where("username ILIKE ? OR nickname ILIKE ? OR email ILIKE ?", like, like, like)
		}
		if filter.Status != nil {
			q = q.Where("status = ?", *filter.Status)
		}
		if filter.RoleID > 0 {
			sub := r.DB(ctx).Table(r.Tables().userRoles).Select("user_id").Where("role_id = ?", filter.RoleID)
			q = q.Where("id IN (?)", sub)
		}
		return q
	}

	var total int64
	if err := build().Count(&total).Error; err != nil {
		return nil, 0, apperr.ErrInternal.Wrap(err)
	}

	users := make([]*model.User, 0, page.Limit)
	if err := build().Order("id DESC").Offset(page.Offset).Limit(page.Limit).Find(&users).Error; err != nil {
		return nil, 0, apperr.ErrInternal.Wrap(err)
	}
	return users, total, nil
}

// ListByIDs 用一次查询按主键批量加载账号。
func (r *UserRepository) ListByIDs(ctx context.Context, ids []int64) ([]*model.User, error) {
	if len(ids) == 0 {
		return nil, nil
	}
	users := make([]*model.User, 0, len(ids))
	if err := r.DB(ctx).Where("id IN ?", ids).Find(&users).Error; err != nil {
		return nil, apperr.ErrInternal.Wrap(err)
	}
	return users, nil
}

// TouchLogin 记录成功登录的元数据。
func (r *UserRepository) TouchLogin(ctx context.Context, id int64, ip string, at time.Time) error {
	err := r.DB(ctx).Model(&model.User{}).Where("id = ?", id).Updates(map[string]any{
		"last_login_at": at,
		"last_login_ip": ip,
	}).Error
	if err != nil {
		return apperr.ErrInternal.Wrap(err)
	}
	return nil
}

// CountByRoleID 统计当前持有某角色的账号数。
func (r *UserRepository) CountByRoleID(ctx context.Context, roleID int64) (int64, error) {
	var count int64
	err := r.DB(ctx).Table(r.Tables().userRoles).Where("role_id = ?", roleID).Count(&count).Error
	if err != nil {
		return 0, apperr.ErrInternal.Wrap(err)
	}
	return count, nil
}

// RolesOfUser 返回账号身上启用中的角色。
// 过滤 status 是有意为之：停用或软删的角色必须立刻失去效果，
// 不能等到 token 过期才失效。
func (r *UserRepository) RolesOfUser(ctx context.Context, userID int64) ([]*model.Role, error) {
	roles := make([]*model.Role, 0, 4)
	err := r.DB(ctx).
		Table(r.Tables().roles+" AS r").
		Select("r.*").
		Joins("JOIN "+r.Tables().userRoles+" AS ur ON ur.role_id = r.id").
		Where("ur.user_id = ?", userID).
		Where("r.status = ?", model.StatusEnabled).
		Where("r.deleted_at IS NULL").
		Order("r.sort ASC, r.id ASC").
		Scan(&roles).Error
	if err != nil {
		return nil, apperr.ErrInternal.Wrap(err)
	}
	return roles, nil
}

// RolesByUserIDs 一次返回多个账号的角色，按用户 ID 分组。
// 它的存在是为了让列表接口不出现 N+1 查询。
func (r *UserRepository) RolesByUserIDs(ctx context.Context, userIDs []int64) (map[int64][]*model.Role, error) {
	result := make(map[int64][]*model.Role, len(userIDs))
	if len(userIDs) == 0 {
		return result, nil
	}

	type row struct {
		UserID int64
		RoleID int64
		Code   string
		Name   string
		Sort   int
		Status int16
	}
	rows := make([]row, 0, len(userIDs))
	err := r.DB(ctx).
		Table(r.Tables().userRoles+" AS ur").
		Select("ur.user_id, r.id AS role_id, r.code, r.name, r.sort, r.status").
		Joins("JOIN "+r.Tables().roles+" AS r ON r.id = ur.role_id AND r.deleted_at IS NULL").
		Where("ur.user_id IN ?", userIDs).
		Order("r.sort ASC, r.id ASC").
		Scan(&rows).Error
	if err != nil {
		return nil, apperr.ErrInternal.Wrap(err)
	}

	for _, item := range rows {
		result[item.UserID] = append(result[item.UserID], &model.Role{
			ID:     item.RoleID,
			Code:   item.Code,
			Name:   item.Name,
			Sort:   item.Sort,
			Status: item.Status,
		})
	}
	return result, nil
}

// RoleIDsOfUser 返回已分配的角色 ID。
func (r *UserRepository) RoleIDsOfUser(ctx context.Context, userID int64) ([]int64, error) {
	ids := make([]int64, 0, 4)
	err := r.DB(ctx).Table(r.Tables().userRoles).Where("user_id = ?", userID).Pluck("role_id", &ids).Error
	if err != nil {
		return nil, apperr.ErrInternal.Wrap(err)
	}
	return ids, nil
}

// replaceRoles 在 base 上覆盖账号的角色分配；调用方负责事务边界。
func replaceRoles(ctx context.Context, base Base, userID int64, roleIDs []int64) error {
	if err := base.DB(ctx).Where("user_id = ?", userID).Delete(&model.UserRole{}).Error; err != nil {
		return apperr.ErrInternal.Wrap(err)
	}
	if len(roleIDs) == 0 {
		return nil
	}
	now := time.Now().UTC()
	links := make([]model.UserRole, 0, len(roleIDs))
	for _, roleID := range roleIDs {
		links = append(links, model.UserRole{UserID: userID, RoleID: roleID, CreatedAt: now})
	}
	if err := base.DB(ctx).Create(&links).Error; err != nil {
		return apperr.ErrInternal.Wrap(err)
	}
	return nil
}

// PermissionCodes 返回账号通过角色获得的去重权限码。
//
// 必须 JOIN roles 并带上 status 与 deleted_at 条件：否则被停用或软删的角色
// 仍会继续贡献权限码，停用角色就无法即时收权。
func (r *UserRepository) PermissionCodes(ctx context.Context, userID int64) ([]string, error) {
	codes := make([]string, 0, 16)
	err := r.DB(ctx).
		Table(r.Tables().menus+" AS m").
		Select("DISTINCT m.permission").
		Joins("JOIN "+r.Tables().roleMenus+" AS rm ON rm.menu_id = m.id").
		Joins("JOIN "+r.Tables().roles+" AS r ON r.id = rm.role_id AND r.status = ? AND r.deleted_at IS NULL", model.StatusEnabled).
		Joins("JOIN "+r.Tables().userRoles+" AS ur ON ur.role_id = rm.role_id").
		Where("ur.user_id = ?", userID).
		Where("m.permission <> ''").
		Where("m.status = ?", model.StatusEnabled).
		Where("m.deleted_at IS NULL").
		Order("m.permission ASC").
		Pluck("m.permission", &codes).Error
	if err != nil {
		return nil, apperr.ErrInternal.Wrap(err)
	}
	return codes, nil
}

// PotentialPermissionCodes 返回账号可能获得的全部权限码。
//
// 与 PermissionCodes 的区别是不按角色、菜单的启停状态过滤：重置密码这类
// "接管账号"的操作必须按潜在权限判断，否则目标账号的角色或菜单在之后被
// 重新启用时，操作者会间接获得自己本来没有的权限。已软删的角色与菜单
// 不可能再恢复，因此仍然排除。
func (r *UserRepository) PotentialPermissionCodes(ctx context.Context, userID int64) ([]string, error) {
	codes := make([]string, 0, 16)
	err := r.DB(ctx).
		Table(r.Tables().menus+" AS m").
		Select("DISTINCT m.permission").
		Joins("JOIN "+r.Tables().roleMenus+" AS rm ON rm.menu_id = m.id").
		Joins("JOIN "+r.Tables().roles+" AS r ON r.id = rm.role_id AND r.deleted_at IS NULL").
		Joins("JOIN "+r.Tables().userRoles+" AS ur ON ur.role_id = rm.role_id").
		Where("ur.user_id = ?", userID).
		Where("m.permission <> ''").
		Where("m.deleted_at IS NULL").
		Order("m.permission ASC").
		Pluck("m.permission", &codes).Error
	if err != nil {
		return nil, apperr.ErrInternal.Wrap(err)
	}
	return codes, nil
}

// IsSuperAdmin 判断账号是否持有内置超管角色，
// 即是否绕过权限校验。
func (r *UserRepository) IsSuperAdmin(ctx context.Context, userID int64) (bool, error) {
	var count int64
	err := r.DB(ctx).
		Table(r.Tables().userRoles+" AS ur").
		Joins("JOIN "+r.Tables().roles+" AS r ON r.id = ur.role_id AND r.deleted_at IS NULL").
		Where("ur.user_id = ?", userID).
		Where("r.code = ?", model.RoleCodeSuperAdmin).
		Where("r.status = ?", model.StatusEnabled).
		Count(&count).Error
	if err != nil {
		return false, apperr.ErrInternal.Wrap(err)
	}
	return count > 0, nil
}

// EnsureRoleAssignment 在尚未分配时把 roleID 授给 userID。
// 首次启动的 bootstrap 用它，重复调用安全。
func (r *UserRepository) EnsureRoleAssignment(ctx context.Context, userID, roleID int64) error {
	var count int64
	if err := r.DB(ctx).Table(r.Tables().userRoles).
		Where("user_id = ? AND role_id = ?", userID, roleID).Count(&count).Error; err != nil {
		return apperr.ErrInternal.Wrap(err)
	}
	if count > 0 {
		return nil
	}
	err := r.DB(ctx).Create(&model.UserRole{UserID: userID, RoleID: roleID, CreatedAt: time.Now().UTC()}).Error
	if err != nil {
		if isUniqueViolation(err) {
			return nil
		}
		return apperr.ErrInternal.Wrap(err)
	}
	return nil
}
