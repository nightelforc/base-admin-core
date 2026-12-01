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

// routeNamePattern 匹配 vue-router 能接受的路由名。
var routeNamePattern = regexp.MustCompile(`^[A-Za-z][A-Za-z0-9_-]{1,63}$`)

// MenuItem 是菜单管理树的一个节点，按钮节点也包含在内。
type MenuItem struct {
	ID         int64       `json:"id"`
	ParentID   int64       `json:"parentId"`
	Type       string      `json:"type"`
	Name       string      `json:"name"`
	Title      string      `json:"title"`
	Path       string      `json:"path"`
	Component  string      `json:"component"`
	Redirect   string      `json:"redirect"`
	Icon       string      `json:"icon"`
	Link       string      `json:"link"`
	Permission string      `json:"permission"`
	Sort       int         `json:"sort"`
	Visible    bool        `json:"visible"`
	KeepAlive  bool        `json:"keepAlive"`
	AffixTab   bool        `json:"affixTab"`
	Status     int16       `json:"status"`
	BuiltIn    bool        `json:"builtIn"`
	CreatedAt  time.Time   `json:"createdAt"`
	Children   []*MenuItem `json:"children"`
}

// MenuInput 是创建/更新的入参。
type MenuInput struct {
	ParentID   int64
	Type       string
	Name       string
	Title      string
	Path       string
	Component  string
	Redirect   string
	Icon       string
	Link       string
	Permission string
	Sort       int
	Visible    bool
	KeepAlive  bool
	AffixTab   bool
	Status     int16
}

// RouteMeta 对齐 vben 的路由 meta 约定。
type RouteMeta struct {
	Title      string `json:"title"`
	Icon       string `json:"icon,omitempty"`
	Order      int    `json:"order,omitempty"`
	HideInMenu bool   `json:"hideInMenu,omitempty"`
	KeepAlive  bool   `json:"keepAlive,omitempty"`
	AffixTab   bool   `json:"affixTab,omitempty"`
	Link       string `json:"link,omitempty"`
	IframeSrc  string `json:"iframeSrc,omitempty"`
}

// Route 是 vben 路由可直接消费的路由记录：`component` 是视图路径，
// 例如 "/system/user/index"（".vue" 后缀由前端补上），或布局/iframe 的哨兵值。
type Route struct {
	Name      string    `json:"name"`
	Path      string    `json:"path"`
	Component string    `json:"component,omitempty"`
	Redirect  string    `json:"redirect,omitempty"`
	Meta      RouteMeta `json:"meta"`
	Children  []*Route  `json:"children,omitempty"`
}

// MenuService 负责导航树和权限注册表。
type MenuService struct {
	menus *repository.MenuRepository
	users *repository.UserRepository
}

// NewMenuService 组装菜单相关用例。
func NewMenuService(menus *repository.MenuRepository, users *repository.UserRepository) *MenuService {
	return &MenuService{menus: menus, users: users}
}

// Tree 以树形返回全部菜单，按钮节点也包含在内。
func (s *MenuService) Tree(ctx context.Context) ([]*MenuItem, error) {
	menus, err := s.menus.ListAll(ctx)
	if err != nil {
		return nil, err
	}
	return buildMenuTree(menus), nil
}

// Create 注册一个菜单节点。
func (s *MenuService) Create(ctx context.Context, in MenuInput) (int64, error) {
	menu, err := s.normalize(ctx, 0, in)
	if err != nil {
		return 0, err
	}
	if err := s.menus.Create(ctx, menu); err != nil {
		return 0, err
	}
	return menu.ID, nil
}

// Update 修改菜单节点。内置节点保留 seeder 管辖的字段，
// 避免部署后被改走样；只有展示字段可以改。
func (s *MenuService) Update(ctx context.Context, id int64, in MenuInput) error {
	existing, err := s.menus.FindByID(ctx, id)
	if err != nil {
		return err
	}

	menu, err := s.normalize(ctx, id, in)
	if err != nil {
		return err
	}

	if existing.IsBuiltIn() {
		if err := assertMenuStructureUnchanged(existing, menu); err != nil {
			return err
		}
	}

	return s.menus.UpdateFields(ctx, id, map[string]any{
		"parent_id":  menu.ParentID,
		"type":       menu.Type,
		"name":       menu.Name,
		"title":      menu.Title,
		"path":       menu.Path,
		"component":  menu.Component,
		"redirect":   menu.Redirect,
		"icon":       menu.Icon,
		"link":       menu.Link,
		"permission": menu.Permission,
		"sort":       menu.Sort,
		"visible":    menu.Visible,
		"keep_alive": menu.KeepAlive,
		"affix_tab":  menu.AffixTab,
		"status":     menu.Status,
	})
}

// Delete 删除叶子菜单。内置节点归 seeder 所有，
// 不能从界面上删除。
func (s *MenuService) Delete(ctx context.Context, id int64) error {
	menu, err := s.menus.FindByID(ctx, id)
	if err != nil {
		return err
	}
	if menu.IsBuiltIn() {
		return apperr.ErrProtectedMenu.WithMessage("内置菜单不允许删除")
	}

	children, err := s.menus.CountChildren(ctx, id)
	if err != nil {
		return err
	}
	if children > 0 {
		return apperr.ErrConflict.WithMessage("请先删除该菜单下的子菜单")
	}
	return s.menus.Delete(ctx, id)
}

// PermissionCodesFor 返回授给用户的权限码。超级管理员的角色
// 不是逐项授权的，所以它拿到的是全量目录。
func (s *MenuService) PermissionCodesFor(ctx context.Context, userID int64) ([]string, error) {
	superAdmin, err := s.users.IsSuperAdmin(ctx, userID)
	if err != nil {
		return nil, err
	}
	if superAdmin {
		return s.menus.AllPermissionCodes(ctx)
	}
	return s.users.PermissionCodes(ctx, userID)
}

// Routes 构建用户可见的路由记录，可直接交给前端路由。
// 按钮节点不在此列：它们只贡献权限码。
func (s *MenuService) Routes(ctx context.Context, userID int64) ([]*Route, error) {
	superAdmin, err := s.users.IsSuperAdmin(ctx, userID)
	if err != nil {
		return nil, err
	}

	var menus []*model.Menu
	if superAdmin {
		menus, err = s.menus.ListAll(ctx)
	} else {
		menus, err = s.menus.ListForUser(ctx, userID)
	}
	if err != nil {
		return nil, err
	}

	routable := make([]*model.Menu, 0, len(menus))
	for _, menu := range menus {
		if menu.IsRoutable() && menu.IsEnabled() {
			routable = append(routable, menu)
		}
	}
	sort.SliceStable(routable, func(i, j int) bool {
		if routable[i].Sort != routable[j].Sort {
			return routable[i].Sort < routable[j].Sort
		}
		return routable[i].ID < routable[j].ID
	})

	return buildRoutes(routable), nil
}

// HomePath 是内置工作台的落地路由。账号被授予该页面时优先落地到这里。
const HomePath = "/dashboard/workbench"

// HomePathFor 返回账号登录后的落地路由：优先内置工作台，没有该页面的
// 权限时退到其路由树里第一个可打开的页面。账号没有任何可访问页面时
// 返回空串，由调用方决定兜底。
func (s *MenuService) HomePathFor(ctx context.Context, userID int64) (string, error) {
	routes, err := s.Routes(ctx, userID)
	if err != nil {
		return "", err
	}
	return pickHomePath(routes), nil
}

// pickHomePath 在用户路由树里挑选落地页：工作台可见时固定用它，
// 否则按展示顺序取第一个可打开的页面。
func pickHomePath(routes []*Route) string {
	if hasPagePath(routes, HomePath) {
		return HomePath
	}
	return firstPagePath(routes)
}

// firstPagePath 按路由树的展示顺序找到第一个可打开的页面。目录节点
// 本身不渲染内容，需要递归到子节点；没有页面的目录不会产生落地路由。
func firstPagePath(routes []*Route) string {
	for _, route := range routes {
		if len(route.Children) > 0 {
			if path := firstPagePath(route.Children); path != "" {
				return path
			}
			continue
		}
		if route.Path != "" && route.Component != "" {
			return route.Path
		}
	}
	return ""
}

// hasPagePath 判断路由树中是否存在指定路径的可打开页面。
func hasPagePath(routes []*Route, path string) bool {
	for _, route := range routes {
		if len(route.Children) == 0 && route.Path == path && route.Component != "" {
			return true
		}
		if hasPagePath(route.Children, path) {
			return true
		}
	}
	return false
}

// normalize 校验并规范化菜单输入。规则按节点类型区分：
//
//   - catalog：path 必须以 / 开头，component 与 permission 一律清空；
//   - menu：path 与 component 都要以 / 开头；permission 可空，非空时动作必须是 list；
//   - button：必须挂在非按钮节点下，permission 必填且动作不能是 list，不产生路由；
//   - embedded/link：link 必须是 http(s) 地址，path 缺省补 /external/<name>，permission 清空。
//
// 名称全局唯一；上级不能是自身，也不能形成环。
func (s *MenuService) normalize(ctx context.Context, id int64, in MenuInput) (*model.Menu, error) {
	menuType := strings.TrimSpace(in.Type)
	if !model.IsValidMenuType(menuType) {
		return nil, apperr.ErrInvalidParams.WithMessage("菜单类型不合法")
	}

	name := strings.TrimSpace(in.Name)
	if !routeNamePattern.MatchString(name) {
		return nil, apperr.ErrInvalidParams.WithMessage("路由名称需为 2-64 位字母、数字、下划线或中划线，且以字母开头")
	}
	title := strings.TrimSpace(in.Title)
	if title == "" {
		return nil, apperr.ErrInvalidParams.WithMessage("请填写菜单标题")
	}

	exists, err := s.menus.ExistsByName(ctx, name, id)
	if err != nil {
		return nil, err
	}
	if exists {
		return nil, apperr.ErrMenuNameTaken
	}

	parentID := in.ParentID
	if parentID < 0 {
		parentID = 0
	}
	if parentID > 0 {
		if parentID == id {
			return nil, apperr.ErrInvalidParams.WithMessage("上级菜单不能是自身")
		}
		parent, err := s.menus.FindByID(ctx, parentID)
		if err != nil {
			return nil, apperr.ErrInvalidParams.WithMessage("上级菜单不存在")
		}
		if parent.Type == model.MenuTypeButton {
			return nil, apperr.ErrInvalidParams.WithMessage("按钮下不能再挂载子菜单")
		}
		if id > 0 {
			if err := s.assertNoCycle(ctx, id, parentID); err != nil {
				return nil, err
			}
		}
	}

	path := strings.TrimSpace(in.Path)
	component := strings.TrimSpace(in.Component)
	link := strings.TrimSpace(in.Link)
	permission := strings.TrimSpace(in.Permission)

	switch menuType {
	case model.MenuTypeCatalog:
		if !strings.HasPrefix(path, "/") {
			return nil, apperr.ErrInvalidParams.WithMessage("目录路径需以 / 开头")
		}
		component = ""
		permission = ""
	case model.MenuTypeMenu:
		if !strings.HasPrefix(path, "/") {
			return nil, apperr.ErrInvalidParams.WithMessage("页面路径需以 / 开头")
		}
		if !strings.HasPrefix(component, "/") {
			return nil, apperr.ErrInvalidParams.WithMessage("页面组件需以 / 开头，例如 /system/user/index")
		}
		if permission != "" {
			if err := validatePermissionCode(permission); err != nil {
				return nil, err
			}
			if model.PermissionAction(permission) != model.PermActionList {
				return nil, apperr.ErrInvalidParams.WithMessage("页面节点的权限动作必须是 list，例如 system:user:list")
			}
		}
	case model.MenuTypeEmbedded, model.MenuTypeLink:
		if !isHTTPURL(link) {
			return nil, apperr.ErrInvalidParams.WithMessage("请填写以 http:// 或 https:// 开头的外部地址")
		}
		component = ""
		permission = ""
		if path == "" {
			path = "/external/" + strings.ToLower(name)
		}
	case model.MenuTypeButton:
		if parentID == 0 {
			return nil, apperr.ErrInvalidParams.WithMessage("按钮必须挂在某个页面下")
		}
		if permission == "" {
			return nil, apperr.ErrInvalidParams.WithMessage("请填写权限标识，例如 system:user:create")
		}
		if err := validatePermissionCode(permission); err != nil {
			return nil, err
		}
		if model.PermissionAction(permission) == model.PermActionList {
			return nil, apperr.ErrInvalidParams.WithMessage("按钮不能使用 list 动作；list 属于页面节点")
		}
		path = ""
		component = ""
	}

	return &model.Menu{
		ParentID:   parentID,
		Type:       menuType,
		Name:       name,
		Title:      title,
		Path:       path,
		Component:  component,
		Redirect:   strings.TrimSpace(in.Redirect),
		Icon:       strings.TrimSpace(in.Icon),
		Link:       link,
		Permission: permission,
		Sort:       in.Sort,
		Visible:    in.Visible,
		KeepAlive:  in.KeepAlive,
		AffixTab:   in.AffixTab,
		Status:     normalizeStatus(in.Status),
	}, nil
}

// validatePermissionCode 校验 `{域}:{资源}:{动作}` 的形状
// 和动作闭集（ADR §4.3）。
func validatePermissionCode(permission string) error {
	if !model.IsValidPermissionCode(permission) {
		return apperr.ErrInvalidParams.WithMessage("权限标识格式应为 域:资源:动作（小写字母、数字或中划线，以字母开头），例如 system:user:create")
	}
	action := model.PermissionAction(permission)
	if !model.IsValidPermissionAction(action) {
		return apperr.ErrInvalidParams.WithMessage("权限动作 %s 不在允许范围内：list/create/update/delete/export/import/assign/copy/reset-password", action)
	}
	return nil
}

// assertMenuStructureUnchanged 守住内置节点中归 seeder 所有的字段。
// 展示字段（title/icon/sort/visible/status/keep_alive/affix_tab）仍可修改；
// redirect 不影响权限，同样可改。
func assertMenuStructureUnchanged(existing, next *model.Menu) error {
	same := existing.ParentID == next.ParentID &&
		existing.Type == next.Type &&
		existing.Name == next.Name &&
		existing.Path == next.Path &&
		existing.Component == next.Component &&
		existing.Permission == next.Permission
	if same {
		return nil
	}
	return apperr.ErrProtectedMenu.WithMessage("内置菜单不允许修改类型、名称、上级、路径、组件或权限标识")
}

// assertNoCycle 从 candidateParent 向上追溯，
// 拒绝最终指回当前菜单的上级。
func (s *MenuService) assertNoCycle(ctx context.Context, id, candidateParent int64) error {
	visited := map[int64]struct{}{id: {}}
	current := candidateParent
	for current > 0 {
		if _, ok := visited[current]; ok {
			return apperr.ErrInvalidParams.WithMessage("上级菜单不能是自身的下级")
		}
		visited[current] = struct{}{}

		parent, err := s.menus.FindByID(ctx, current)
		if err != nil {
			return nil
		}
		current = parent.ParentID
	}
	return nil
}

func buildMenuTree(menus []*model.Menu) []*MenuItem {
	nodes := make(map[int64]*MenuItem, len(menus))
	for _, menu := range menus {
		nodes[menu.ID] = &MenuItem{
			ID:         menu.ID,
			ParentID:   menu.ParentID,
			Type:       menu.Type,
			Name:       menu.Name,
			Title:      menu.Title,
			Path:       menu.Path,
			Component:  menu.Component,
			Redirect:   menu.Redirect,
			Icon:       menu.Icon,
			Link:       menu.Link,
			Permission: menu.Permission,
			Sort:       menu.Sort,
			Visible:    menu.Visible,
			KeepAlive:  menu.KeepAlive,
			AffixTab:   menu.AffixTab,
			Status:     menu.Status,
			BuiltIn:    menu.BuiltIn,
			CreatedAt:  menu.CreatedAt,
			Children:   make([]*MenuItem, 0, 4),
		}
	}

	roots := make([]*MenuItem, 0, 8)
	for _, menu := range menus {
		node := nodes[menu.ID]
		if parent, ok := nodes[menu.ParentID]; ok && menu.ParentID != 0 {
			parent.Children = append(parent.Children, node)
			continue
		}
		roots = append(roots, node)
	}

	var order func(items []*MenuItem)
	order = func(items []*MenuItem) {
		sort.SliceStable(items, func(i, j int) bool {
			if items[i].Sort != items[j].Sort {
				return items[i].Sort < items[j].Sort
			}
			return items[i].ID < items[j].ID
		})
		for _, item := range items {
			order(item.Children)
		}
	}
	order(roots)
	return roots
}

func buildRoutes(menus []*model.Menu) []*Route {
	nodes := make(map[int64]*Route, len(menus))
	for _, menu := range menus {
		nodes[menu.ID] = toRoute(menu)
	}

	roots := make([]*Route, 0, 8)
	for _, menu := range menus {
		route := nodes[menu.ID]
		if parent, ok := nodes[menu.ParentID]; ok && menu.ParentID != 0 {
			parent.Children = append(parent.Children, route)
			continue
		}
		roots = append(roots, route)
	}

	var finish func(items []*Route)
	finish = func(items []*Route) {
		for _, item := range items {
			if len(item.Children) > 0 {
				// vben 会清空任何含子路由的 component，
				// 未配置 redirect 时回退到第一个子路由。
				item.Component = ""
				if item.Redirect == "" && strings.HasPrefix(item.Children[0].Path, "/") {
					item.Redirect = item.Children[0].Path
				}
			}
			finish(item.Children)
		}
	}
	finish(roots)
	return roots
}

func toRoute(menu *model.Menu) *Route {
	route := &Route{
		Name: menu.Name,
		Path: menu.Path,
		Meta: RouteMeta{
			Title:      menu.Title,
			Icon:       menu.Icon,
			Order:      menu.Sort,
			HideInMenu: !menu.Visible,
			KeepAlive:  menu.KeepAlive,
			AffixTab:   menu.AffixTab,
		},
	}

	switch menu.Type {
	case model.MenuTypeMenu:
		route.Component = menu.Component
	case model.MenuTypeEmbedded:
		route.Component = "IFrameView"
		route.Meta.IframeSrc = menu.Link
	case model.MenuTypeLink:
		route.Component = "IFrameView"
		route.Meta.Link = menu.Link
	}
	route.Redirect = menu.Redirect
	return route
}

func isHTTPURL(value string) bool {
	return strings.HasPrefix(value, "http://") || strings.HasPrefix(value, "https://")
}
