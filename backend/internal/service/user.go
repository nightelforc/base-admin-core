package service

import (
	"context"
	"regexp"
	"strings"
	"time"

	"gorm.io/gorm"

	"github.com/nightelforc/base-admin-core/backend/internal/model"
	"github.com/nightelforc/base-admin-core/backend/internal/repository"
	"github.com/nightelforc/base-admin-core/backend/pkg/apperr"
	"github.com/nightelforc/base-admin-core/backend/pkg/password"
)

// usernamePattern 让账号名对 URL 和日志都友好。
var usernamePattern = regexp.MustCompile(`^[a-zA-Z0-9_.-]{3,32}$`)

// UserListItem 是账号列表的一行；角色已解析好，
// 表格渲染时不会再产生 N+1 请求。
type UserListItem struct {
	ID          int64      `json:"id"`
	Username    string     `json:"username"`
	Nickname    string     `json:"nickname"`
	Email       string     `json:"email"`
	Phone       string     `json:"phone"`
	Avatar      string     `json:"avatar"`
	Remark      string     `json:"remark"`
	Status      int16      `json:"status"`
	RoleIDs     []int64    `json:"roleIds"`
	RoleCodes   []string   `json:"roleCodes"`
	RoleNames   []string   `json:"roleNames"`
	LastLoginAt *time.Time `json:"lastLoginAt"`
	LastLoginIP string     `json:"lastLoginIp"`
	CreatedAt   time.Time  `json:"createdAt"`
}

// ListUsersInput 是账号列表的查询条件。
type ListUsersInput struct {
	Keyword  string
	Status   *int16
	RoleID   int64
	Page     int
	PageSize int
}

// CreateUserInput 描述要创建的新账号。
type CreateUserInput struct {
	Username string
	Password string
	Nickname string
	Email    string
	Phone    string
	Remark   string
	Status   int16
	RoleIDs  []int64
}

// UpdateUserInput 描述账号修改。用户名不可变，
// 这样审计记录始终有意义。
type UpdateUserInput struct {
	Nickname string
	Email    string
	Phone    string
	Remark   string
	Status   int16
	RoleIDs  []int64
}

// SessionRevoker 是撤销账号全部会话的最小依赖。
//
// 抽成接口是为了在单元/集成测试里注入假实现，避免为了测试"改密后踢会话"
// 去连真实 Redis。
type SessionRevoker interface {
	DeleteAllForUser(ctx context.Context, userID int64) error
}

// UserService 负责账号生命周期。
type UserService struct {
	users    *repository.UserRepository
	roles    *repository.RoleRepository
	hasher   *password.Hasher
	sessions SessionRevoker
}

// NewUserService 组装账号相关用例。
func NewUserService(users *repository.UserRepository, roles *repository.RoleRepository, hasher *password.Hasher, sessions SessionRevoker) *UserService {
	return &UserService{users: users, roles: roles, hasher: hasher, sessions: sessions}
}

// List 返回一页账号，并带上各自的角色。
func (s *UserService) List(ctx context.Context, in ListUsersInput) ([]UserListItem, int64, error) {
	page := repository.Page{Offset: (in.Page - 1) * in.PageSize, Limit: in.PageSize}
	users, total, err := s.users.List(ctx, repository.UserFilter{
		Keyword: in.Keyword,
		Status:  in.Status,
		RoleID:  in.RoleID,
		Page:    page,
	})
	if err != nil {
		return nil, 0, err
	}

	ids := make([]int64, 0, len(users))
	for _, user := range users {
		ids = append(ids, user.ID)
	}
	rolesByUser, err := s.users.RolesByUserIDs(ctx, ids)
	if err != nil {
		return nil, 0, err
	}

	items := make([]UserListItem, 0, len(users))
	for _, user := range users {
		item := UserListItem{
			ID:          user.ID,
			Username:    user.Username,
			Nickname:    user.Nickname,
			Email:       user.Email,
			Phone:       user.Phone,
			Avatar:      user.Avatar,
			Remark:      user.Remark,
			Status:      user.Status,
			LastLoginAt: user.LastLoginAt,
			LastLoginIP: user.LastLoginIP,
			CreatedAt:   user.CreatedAt,
			RoleIDs:     []int64{},
			RoleCodes:   []string{},
			RoleNames:   []string{},
		}
		for _, role := range rolesByUser[user.ID] {
			item.RoleIDs = append(item.RoleIDs, role.ID)
			item.RoleCodes = append(item.RoleCodes, role.Code)
			item.RoleNames = append(item.RoleNames, role.Name)
		}
		items = append(items, item)
	}
	return items, total, nil
}

// Create 注册新账号并分配角色。
func (s *UserService) Create(ctx context.Context, actor Actor, in CreateUserInput) (int64, error) {
	username := strings.TrimSpace(in.Username)
	if !usernamePattern.MatchString(username) {
		return 0, apperr.ErrInvalidParams.WithMessage("用户名需为 3-32 位字母、数字、下划线、点或中划线")
	}
	if err := s.hasher.Validate(in.Password); err != nil {
		return 0, err
	}
	roleIDs := uniqueIDs(in.RoleIDs)
	if err := s.assertRoles(ctx, roleIDs, true); err != nil {
		return 0, err
	}
	if err := s.assertRoleGrant(ctx, actor, 0, roleIDs); err != nil {
		return 0, err
	}

	exists, err := s.users.ExistsByUsername(ctx, username, 0)
	if err != nil {
		return 0, err
	}
	if exists {
		return 0, apperr.ErrUsernameTaken
	}

	hash, err := s.hasher.Hash(in.Password)
	if err != nil {
		return 0, err
	}

	user := &model.User{
		Username:     username,
		PasswordHash: hash,
		Nickname:     strings.TrimSpace(in.Nickname),
		Email:        strings.TrimSpace(in.Email),
		Phone:        strings.TrimSpace(in.Phone),
		Remark:       strings.TrimSpace(in.Remark),
		Status:       statusOrDefault(in.Status),
	}
	if err := s.users.CreateWithRoles(ctx, user, roleIDs); err != nil {
		return 0, err
	}
	return user.ID, nil
}

// Update 修改已有账号。调用者不能停用自己、
// 不能授出自己不可能持有的角色，也不能去掉最后一个启用中的超级管理员。
func (s *UserService) Update(ctx context.Context, actor Actor, id int64, in UpdateUserInput) error {
	status := normalizeStatus(in.Status)
	if actor.UserID == id && status == model.StatusDisabled {
		return apperr.ErrCannotDisableSelf
	}
	if status == model.StatusDisabled {
		if err := s.assertSuperAdminSurvives(ctx, id); err != nil {
			return err
		}
	}
	roleIDs := uniqueIDs(in.RoleIDs)
	if err := s.assertRoles(ctx, roleIDs, true); err != nil {
		return err
	}
	if err := s.assertRoleGrant(ctx, actor, id, roleIDs); err != nil {
		return err
	}

	// 先撤销会话再写库，避免留下“已停用但旧会话还在”的窗口。
	bumpVersion, err := s.revokeSessionsForStatusChange(ctx, id, status)
	if err != nil {
		return err
	}
	fields := map[string]any{
		"nickname": strings.TrimSpace(in.Nickname),
		"email":    strings.TrimSpace(in.Email),
		"phone":    strings.TrimSpace(in.Phone),
		"remark":   strings.TrimSpace(in.Remark),
		"status":   status,
	}
	if bumpVersion {
		fields["auth_version"] = gorm.Expr("auth_version + 1")
	}
	return s.users.UpdateWithRoles(ctx, id, fields, roleIDs)
}

// Delete 软删账号。
func (s *UserService) Delete(ctx context.Context, actorID, id int64) error {
	if actorID == id {
		return apperr.ErrCannotDeleteSelf
	}
	if err := s.assertSuperAdminSurvives(ctx, id); err != nil {
		return err
	}
	if err := s.users.Delete(ctx, id); err != nil {
		return err
	}
	// 账号删除后立刻让它已签发的会话失效，避免旧令牌继续在 TTL 内可用。
	return s.sessions.DeleteAllForUser(ctx, id)
}

// ResetPassword 由管理员设置一个新密码。
//
// 重置密码等价于接管账号，所以目标账号是超管时必须由超管本人操作：
// 否则持有 reset-password 码的普通管理员可以直接改掉超管密码再登录，
// 这会绕过"超管角色不可授予他人"的约束。同理，非超管只能重置潜在权限
// 不高于自己的账号，否则等于借重置密码接管一个更高权限的账号。
func (s *UserService) ResetPassword(ctx context.Context, actor Actor, id int64, password string) error {
	if err := s.assertPasswordResetAllowed(ctx, actor, id); err != nil {
		return err
	}
	if err := s.hasher.Validate(password); err != nil {
		return err
	}

	hash, err := s.hasher.Hash(password)
	if err != nil {
		return err
	}
	if err := s.users.UpdatePassword(ctx, id, hash); err != nil {
		return err
	}
	// 用新凭据强制该用户在所有地方重新登录。
	return s.sessions.DeleteAllForUser(ctx, id)
}

// assertPasswordResetAllowed 查询目标账号身份后执行重置密码的目标校验。
// 超管跳过查询：超管本来就可以重置任何账号。
func (s *UserService) assertPasswordResetAllowed(ctx context.Context, actor Actor, userID int64) error {
	if actor.SuperAdmin || actor.UserID == userID {
		return nil
	}
	targetIsSuperAdmin, err := s.users.IsSuperAdmin(ctx, userID)
	if err != nil {
		return err
	}
	if targetIsSuperAdmin {
		return passwordResetGuard(actor, userID, true, nil)
	}
	codes, err := s.users.PotentialPermissionCodes(ctx, userID)
	if err != nil {
		return err
	}
	return passwordResetGuard(actor, userID, false, codes)
}

// passwordResetGuard 是"能否重置目标账号密码"的纯规则，单独拆出来便于
// 单元测试覆盖：
//   - 超管不受限制，用户可以重置自己；
//   - 非超管不能重置超管账号；
//   - 非超管重置他人时，目标的潜在权限必须是调用者已有权限的子集，
//     否则等于借重置密码接管一个权限更高的账号。
func passwordResetGuard(actor Actor, targetUserID int64, targetIsSuperAdmin bool, targetCodes []string) error {
	if actor.SuperAdmin || actor.UserID == targetUserID {
		return nil
	}
	if targetIsSuperAdmin {
		return apperr.ErrForbidden.WithMessage("只有超级管理员可以重置超级管理员账号的密码")
	}
	if missing := actor.MissingPermissions(targetCodes); len(missing) > 0 {
		return apperr.ErrForbidden.WithMessage("目标账号拥有你没有的权限，不能重置其密码：%s", strings.Join(missing, "、"))
	}
	return nil
}

// SetStatus 启用或停用账号。
func (s *UserService) SetStatus(ctx context.Context, actorID, id int64, status int16) error {
	status = normalizeStatus(status)
	if actorID == id && status == model.StatusDisabled {
		return apperr.ErrCannotDisableSelf
	}
	if status == model.StatusDisabled {
		if err := s.assertSuperAdminSurvives(ctx, id); err != nil {
			return err
		}
	}

	// 与 Update 共用同一套撤销语义，并兜住历史上未清会话的停用账号。
	bumpVersion, err := s.revokeSessionsForStatusChange(ctx, id, status)
	if err != nil {
		return err
	}
	fields := map[string]any{"status": status}
	if bumpVersion {
		fields["auth_version"] = gorm.Expr("auth_version + 1")
	}
	return s.users.UpdateFields(ctx, id, fields)
}

// revokeSessionsForStatusChange 读取当前状态，在账号进入或离开停用状态时吊销全部会话。
//
// 停用必须清会话，否则重新启用后旧令牌会恢复可用；从停用恢复启用时再清一次，
// 是为了兜住历史上通过“编辑用户”停用、当时没有执行清理的账号。调用点都在写库
// 之前，Redis 故障时状态保持不变，不会留下“已停用但会话还在”的窗口。
//
// 返回是否需要在同一条 UPDATE 里递增凭据版本号：并发登录可能在会话清理之后
// 仍写入一条旧版本会话，版本号递增保证这条会话在鉴权时被拒绝（BE-03）。
func (s *UserService) revokeSessionsForStatusChange(ctx context.Context, id int64, to int16) (bool, error) {
	current, err := s.users.FindByID(ctx, id)
	if err != nil {
		return false, err
	}
	if !statusChangeNeedsSessionRevoke(current.Status, to) {
		return false, nil
	}
	if err := s.sessions.DeleteAllForUser(ctx, id); err != nil {
		return false, err
	}
	return true, nil
}

// statusChangeNeedsSessionRevoke 判断状态变更是否涉及停用：
// 进入停用或离开停用都必须清理会话，重复写入同一启用状态则无需清理。
func statusChangeNeedsSessionRevoke(from, to int16) bool {
	return from == model.StatusDisabled || to == model.StatusDisabled
}

// assertRoleGrant 在角色分配变化时执行 ADR §9.7 的提权规则。
// userID == 0 表示新建账号，此时请求里的每个角色都算新增。
//
//   - 只有超级管理员可以授予或回收 super_admin 角色；
//   - 非超管调用者只能授出自己已持有的权限码。
func (s *UserService) assertRoleGrant(ctx context.Context, actor Actor, userID int64, roleIDs []int64) error {
	requested := idSet(roleIDs)
	current := make(map[int64]struct{})
	if userID > 0 {
		ids, err := s.users.RoleIDsOfUser(ctx, userID)
		if err != nil {
			return err
		}
		current = idSet(ids)
	}

	superRoleID := int64(0)
	if superRole, err := s.roles.FindByCode(ctx, model.RoleCodeSuperAdmin); err == nil {
		superRoleID = superRole.ID
	}
	_, wantsSuper := requested[superRoleID]

	// 降级最后一个启用中的超级管理员永远不被允许，
	// 即使操作者是另一个超级管理员也不行。
	isSuper := false
	if userID > 0 {
		var err error
		isSuper, err = s.users.IsSuperAdmin(ctx, userID)
		if err != nil {
			return err
		}
	}
	if userID > 0 && isSuper && !wantsSuper {
		if err := s.assertSuperAdminSurvives(ctx, userID); err != nil {
			return err
		}
	}
	// super_admin 只属于引导账号。把它授给其他账号一律拒绝，
	// 超管自己操作也不行；这也让它不会出现在界面展示的可分配集合里。
	if wantsSuper && !isSuper {
		return apperr.ErrProtectedRole.WithMessage("系统只保留一个超级管理员账号，不能将超级管理员角色授予其他账号")
	}

	// 超管调用者跳过"只能授出自己已有权限"的检查；但上面的单超管规则
	// 对超管同样生效，所以超管也不能把这个身份授给别的账号。
	if actor.SuperAdmin {
		return nil
	}
	// 非超管调用者在这里只可能试图回收超管角色：授予请求已被上一条规则拒绝。
	if isSuper && !wantsSuper {
		return apperr.ErrForbidden.WithMessage("只有超级管理员可以授予或回收超级管理员角色")
	}

	codes := make([]string, 0, len(requested)*4)
	for id := range requested {
		if _, ok := current[id]; ok {
			continue
		}
		roleCodes, err := s.roles.PermissionCodesOfRole(ctx, id)
		if err != nil {
			return err
		}
		codes = append(codes, roleCodes...)
	}
	if missing := actor.MissingPermissions(codes); len(missing) > 0 {
		return apperr.ErrForbidden.WithMessage("不能授出自己没有的权限：%s", strings.Join(missing, "、"))
	}
	return nil
}

// assertRoles 校验引用的角色存在；requireOne 还会拒绝空选择，
// 空选择会让账号失去任何访问能力。
func (s *UserService) assertRoles(ctx context.Context, roleIDs []int64, requireOne bool) error {
	unique := uniqueIDs(roleIDs)
	if len(unique) == 0 {
		if requireOne {
			return apperr.ErrInvalidParams.WithMessage("请至少选择一个角色")
		}
		return nil
	}

	for _, id := range unique {
		if _, err := s.roles.FindByID(ctx, id); err != nil {
			return apperr.ErrInvalidParams.WithMessage("角色不存在或已被删除")
		}
	}
	return nil
}

// assertSuperAdminSurvives 拒绝会让系统失去最后一个启用超管的操作。
func (s *UserService) assertSuperAdminSurvives(ctx context.Context, userID int64) error {
	superAdmin, err := s.users.IsSuperAdmin(ctx, userID)
	if err != nil || !superAdmin {
		return err
	}

	role, err := s.roles.FindByCode(ctx, model.RoleCodeSuperAdmin)
	if err != nil {
		return nil
	}
	remaining, err := s.users.CountEnabledByRoleID(ctx, role.ID)
	if err != nil {
		return err
	}
	if remaining <= 1 {
		return apperr.ErrProtectedRole.WithMessage("系统需要保留至少一个启用的超级管理员")
	}
	return nil
}

func normalizeStatus(status int16) int16 {
	if status == model.StatusEnabled {
		return model.StatusEnabled
	}
	return model.StatusDisabled
}

// statusOrDefault 把零值当作"启用"，这样创建账号时省略该字段
// 不会误建出一个被锁定的账号。
func statusOrDefault(status int16) int16 {
	if status == model.StatusDisabled {
		return model.StatusDisabled
	}
	return model.StatusEnabled
}
