package service

import (
	"context"
	"sort"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/nightelforc/base-admin-core/backend/internal/model"
	"github.com/nightelforc/base-admin-core/backend/internal/repository"
	"github.com/nightelforc/base-admin-core/backend/pkg/apperr"
)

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

// MenuDisplayInput 是菜单展示字段的入参。菜单的结构字段（类型、名称、
// 路径、组件、外链、权限码、上下级、启停状态）由 seed/代码维护，
// 后台只能调整展示效果。
type MenuDisplayInput struct {
	Title   string
	Sort    int
	Visible bool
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

// UpdateDisplay 只调整菜单的展示字段：标题、排序、是否显示。
// 结构字段没有入参，因此改不了类型、路径、权限码或启停状态。
func (s *MenuService) UpdateDisplay(ctx context.Context, id int64, in MenuDisplayInput) error {
	if _, err := s.menus.FindByID(ctx, id); err != nil {
		return err
	}

	title := strings.TrimSpace(in.Title)
	if title == "" {
		return apperr.ErrInvalidParams.WithMessage("请填写菜单标题")
	}
	if utf8.RuneCountInString(title) > 64 {
		return apperr.ErrInvalidParams.WithMessage("菜单标题不能超过 64 个字符")
	}

	return s.menus.UpdateFields(ctx, id, map[string]any{
		"title":   title,
		"sort":    in.Sort,
		"visible": in.Visible,
	})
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
