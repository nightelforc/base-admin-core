package service

import (
	"context"
	"regexp"
	"sort"
	"strings"
	"time"

	"github.com/nightelforc/base-admin-core/backend/internal/model"
	"github.com/nightelforc/base-admin-core/backend/internal/repository"
	"github.com/nightelforc/base-admin-core/backend/pkg/apperr"
)

// roleCodePattern 限制角色 code 的字符集，保证它能安全地嵌进权限码和 JWT 声明。
var roleCodePattern = regexp.MustCompile(`^[a-z][a-z0-9_]{1,63}$`)

// RoleListItem 是角色表格的一行。
type RoleListItem struct {
	ID          int64     `json:"id"`
	Code        string    `json:"code"`
	Name        string    `json:"name"`
	Description string    `json:"description"`
	Sort        int       `json:"sort"`
	Status      int16     `json:"status"`
	BuiltIn     bool      `json:"builtIn"`
	UserCount   int64     `json:"userCount"`
	CreatedAt   time.Time `json:"createdAt"`
}

// RoleOption 是下拉和分配弹窗使用的精简结构。
type RoleOption struct {
	ID   int64  `json:"id"`
	Code string `json:"code"`
	Name string `json:"name"`
}

// RoleInput 是创建/更新的入参。
type RoleInput struct {
	Code        string
	Name        string
	Description string
	Sort        int
	Status      int16
}

// RoleService 负责角色及其菜单授权。
type RoleService struct {
	roles *repository.RoleRepository
	users *repository.UserRepository
	menus *repository.MenuRepository
}

// NewRoleService 组装角色相关用例。
func NewRoleService(roles *repository.RoleRepository, users *repository.UserRepository, menus *repository.MenuRepository) *RoleService {
	return &RoleService{roles: roles, users: users, menus: menus}
}

// List 返回一页角色，并带上各自的用户数。
func (s *RoleService) List(ctx context.Context, keyword string, status *int16, page, pageSize int) ([]RoleListItem, int64, error) {
	roles, total, err := s.roles.List(ctx, repository.RoleFilter{
		Keyword: keyword,
		Status:  status,
		Page:    repository.Page{Offset: (page - 1) * pageSize, Limit: pageSize},
	})
	if err != nil {
		return nil, 0, err
	}

	items := make([]RoleListItem, 0, len(roles))
	for _, role := range roles {
		count, err := s.roles.CountUsers(ctx, role.ID)
		if err != nil {
			return nil, 0, err
		}
		items = append(items, RoleListItem{
			ID:          role.ID,
			Code:        role.Code,
			Name:        role.Name,
			Description: role.Description,
			Sort:        role.Sort,
			Status:      role.Status,
			BuiltIn:     role.IsBuiltIn(),
			UserCount:   count,
			CreatedAt:   role.CreatedAt,
		})
	}
	return items, total, nil
}

// Options 列出启用中的角色，供下拉选择。
func (s *RoleService) Options(ctx context.Context) ([]RoleOption, error) {
	roles, err := s.roles.AllEnabled(ctx)
	if err != nil {
		return nil, err
	}

	options := make([]RoleOption, 0, len(roles))
	for _, role := range roles {
		options = append(options, RoleOption{ID: role.ID, Code: role.Code, Name: role.Name})
	}
	return options, nil
}

// Create 注册角色。
func (s *RoleService) Create(ctx context.Context, in RoleInput) (int64, error) {
	role, err := s.buildNewRole(ctx, in)
	if err != nil {
		return 0, err
	}
	if err := s.roles.Create(ctx, role); err != nil {
		return 0, err
	}
	return role.ID, nil
}

// Copy 以现有角色为模板创建新角色，连同其菜单授权一起复制。
//
// 副本会继承源角色的全部权限码，因此必须做与 AssignMenus 相同的提权校验：
// 否则一个能复制角色的运营可以复制自己够不到的高权限角色，再授给自己
// （ADR §9.7）。super_admin 本身永久禁止复制。
func (s *RoleService) Copy(ctx context.Context, actor Actor, sourceID int64, in RoleInput) (int64, error) {
	source, err := s.roles.FindByID(ctx, sourceID)
	if err != nil {
		return 0, err
	}
	if source.IsSuperAdmin() {
		return 0, apperr.ErrProtectedRole.WithMessage("超级管理员角色不可复制")
	}

	role, err := s.buildNewRole(ctx, in)
	if err != nil {
		return 0, err
	}

	all, err := s.menus.ListAll(ctx)
	if err != nil {
		return 0, err
	}
	sourceMenuIDs, err := s.roles.MenuIDsOfRole(ctx, sourceID)
	if err != nil {
		return 0, err
	}

	// 源角色可能残留已删除菜单的关联；只复制仍存在的节点并补齐祖先，
	// 让副本的 role_menus 与 AssignMenus 写入的形状一致。
	byID := make(map[int64]struct{}, len(all))
	for _, menu := range all {
		byID[menu.ID] = struct{}{}
	}
	existing := make([]int64, 0, len(sourceMenuIDs))
	for _, id := range sourceMenuIDs {
		if _, ok := byID[id]; ok {
			existing = append(existing, id)
		}
	}
	menuIDs, err := expandAncestors(all, existing)
	if err != nil {
		return 0, err
	}

	if missing := actor.MissingPermissions(permissionCodesOfMenus(all, menuIDs)); len(missing) > 0 {
		return 0, apperr.ErrForbidden.WithMessage("不能复制包含自己没有的权限的角色：%s", strings.Join(missing, "、"))
	}

	if err := s.roles.CreateWithMenus(ctx, role, menuIDs); err != nil {
		return 0, err
	}
	return role.ID, nil
}

// buildNewRole 校验新建与复制共用的入参，并组装待插入的角色。
func (s *RoleService) buildNewRole(ctx context.Context, in RoleInput) (*model.Role, error) {
	code := strings.TrimSpace(in.Code)
	name := strings.TrimSpace(in.Name)
	if !roleCodePattern.MatchString(code) {
		return nil, apperr.ErrInvalidParams.WithMessage("角色标识需为 2-64 位小写字母、数字或下划线，且以字母开头")
	}
	if name == "" {
		return nil, apperr.ErrInvalidParams.WithMessage("请填写角色名称")
	}
	if isReservedRoleCode(code) {
		return nil, apperr.ErrInvalidParams.WithMessage("角色标识 %s 为系统保留值", code)
	}

	exists, err := s.roles.ExistsByCode(ctx, code, 0)
	if err != nil {
		return nil, err
	}
	if exists {
		return nil, apperr.ErrRoleCodeTaken
	}

	return &model.Role{
		Code:        code,
		Name:        name,
		Description: strings.TrimSpace(in.Description),
		Sort:        in.Sort,
		Status:      normalizeStatus(in.Status),
	}, nil
}

// Update 修改角色。内置角色保持 code 不变且始终启用，
// 避免权限模型被界面操作破坏。
func (s *RoleService) Update(ctx context.Context, id int64, in RoleInput) error {
	role, err := s.roles.FindByID(ctx, id)
	if err != nil {
		return err
	}

	name := strings.TrimSpace(in.Name)
	if name == "" {
		return apperr.ErrInvalidParams.WithMessage("请填写角色名称")
	}

	fields := map[string]any{
		"name":        name,
		"description": strings.TrimSpace(in.Description),
		"sort":        in.Sort,
	}

	if !role.IsBuiltIn() {
		code := strings.TrimSpace(in.Code)
		if !roleCodePattern.MatchString(code) {
			return apperr.ErrInvalidParams.WithMessage("角色标识需为 2-64 位小写字母、数字或下划线，且以字母开头")
		}
		if isReservedRoleCode(code) {
			return apperr.ErrInvalidParams.WithMessage("角色标识 %s 为系统保留值", code)
		}
		exists, err := s.roles.ExistsByCode(ctx, code, id)
		if err != nil {
			return err
		}
		if exists {
			return apperr.ErrRoleCodeTaken
		}
		fields["code"] = code
		fields["status"] = normalizeStatus(in.Status)
	}

	return s.roles.UpdateFields(ctx, id, fields)
}

// Delete 删除既非内置、也没有分配给任何人的角色。
func (s *RoleService) Delete(ctx context.Context, id int64) error {
	role, err := s.roles.FindByID(ctx, id)
	if err != nil {
		return err
	}
	if role.IsBuiltIn() {
		return apperr.ErrProtectedRole
	}

	count, err := s.roles.CountUsers(ctx, id)
	if err != nil {
		return err
	}
	if count > 0 {
		return apperr.ErrRoleInUse
	}
	return s.roles.Delete(ctx, id)
}

// MenuIDs 返回角色已授权的菜单 ID。super_admin 靠 code 短路拥有全部权限，
// 因此返回全量树（只读）。
func (s *RoleService) MenuIDs(ctx context.Context, id int64) ([]int64, error) {
	role, err := s.roles.FindByID(ctx, id)
	if err != nil {
		return nil, err
	}
	if role.IsSuperAdmin() {
		return s.menus.AllIDs(ctx)
	}
	return s.roles.MenuIDsOfRole(ctx, id)
}

// AssignMenus 覆盖式替换角色的菜单授权。
//
// 非超管调用者只能授出自己已持有的权限码：否则一个能管角色的运营
// 可以先造一个携带自己被禁止权限的角色，再授给自己（ADR §9.7）。
//
// 授予集合会对祖先封闭：勾了按钮，所属页面与目录自动一并授予。
// 界面会做同样的事，但接口才是权威——直接调接口塞一串按钮 ID 时，
// 若不补齐，就会留下"有动作码、却没有页面入口"的幽灵授权。
func (s *RoleService) AssignMenus(ctx context.Context, actor Actor, id int64, menuIDs []int64) error {
	role, err := s.roles.FindByID(ctx, id)
	if err != nil {
		return err
	}
	if role.IsSuperAdmin() {
		return apperr.ErrProtectedRole.WithMessage("超级管理员角色默认拥有全部权限，无需分配")
	}

	all, err := s.menus.ListAll(ctx)
	if err != nil {
		return err
	}

	// 授权是覆盖式替换：先确认每个 ID 都还能查到，
	// 免得把已删除的菜单写进关联表，留下看不见的脏授权。
	granted, err := expandAncestors(all, uniqueIDs(menuIDs))
	if err != nil {
		return err
	}

	// 补祖先会扩大授予集合，提权校验必须基于补完之后的码。
	if missing := actor.MissingPermissions(permissionCodesOfMenus(all, granted)); len(missing) > 0 {
		return apperr.ErrForbidden.WithMessage("不能授出自己没有的权限：%s", strings.Join(missing, "、"))
	}

	return s.roles.ReplaceMenus(ctx, id, granted)
}

// permissionCodesOfMenus 取出给定菜单节点上的非空权限码。
func permissionCodesOfMenus(all []*model.Menu, menuIDs []int64) []string {
	codeByID := make(map[int64]string, len(all))
	for _, menu := range all {
		if menu.Permission != "" {
			codeByID[menu.ID] = menu.Permission
		}
	}
	codes := make([]string, 0, len(menuIDs))
	for _, menuID := range menuIDs {
		if code, ok := codeByID[menuID]; ok {
			codes = append(codes, code)
		}
	}
	return codes
}

// expandAncestors 把授予集合补成对祖先封闭的 ID 列表（升序、去重）。
//
// 菜单树的父子关系只是导航结构，但授权落在节点上：只授按钮、不授页面，
// 会出现权限码生效而界面没有入口的中间态。这里统一补齐，让 role_menus
// 始终是若干棵完整的子树。
func expandAncestors(all []*model.Menu, ids []int64) ([]int64, error) {
	byID := make(map[int64]*model.Menu, len(all))
	for _, menu := range all {
		byID[menu.ID] = menu
	}

	seen := make(map[int64]struct{}, len(ids))
	granted := make([]int64, 0, len(ids))
	for _, id := range ids {
		menu, ok := byID[id]
		if !ok {
			return nil, apperr.ErrInvalidParams.WithMessage("存在已被删除的菜单，请刷新后重试")
		}
		for menu.ParentID > 0 {
			if _, ok := seen[menu.ID]; !ok {
				seen[menu.ID] = struct{}{}
				granted = append(granted, menu.ID)
			}
			parent, ok := byID[menu.ParentID]
			if !ok {
				return nil, apperr.ErrInvalidParams.WithMessage("菜单 %s 的上级已被删除，请先修复菜单树", menu.Name)
			}
			menu = parent
		}
		if _, ok := seen[menu.ID]; !ok {
			seen[menu.ID] = struct{}{}
			granted = append(granted, menu.ID)
		}
	}
	sort.Slice(granted, func(i, j int) bool { return granted[i] < granted[j] })
	return granted, nil
}

func isReservedRoleCode(code string) bool {
	return code == model.RoleCodeSuperAdmin
}
