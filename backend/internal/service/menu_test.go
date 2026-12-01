package service

import "testing"

// workbenchTreeFixture 是全量菜单树：概览 → 工作台，系统管理 → 角色管理。
func workbenchTreeFixture() []*Route {
	return []*Route{
		{
			Path: "/dashboard",
			Children: []*Route{
				{Path: "/dashboard/workbench", Component: "/dashboard/index"},
			},
		},
		{
			Path: "/system",
			Children: []*Route{
				{Path: "/system/role", Component: "/system/role/index"},
			},
		},
	}
}

func TestPickHomePathPrefersWorkbench(t *testing.T) {
	routes := []*Route{
		{
			Path: "/system",
			Children: []*Route{
				{Path: "/system/role", Component: "/system/role/index"},
			},
		},
		{
			Path: "/dashboard",
			Children: []*Route{
				{Path: "/dashboard/workbench", Component: "/dashboard/index"},
			},
		},
	}
	if got := pickHomePath(routes); got != HomePath {
		t.Fatalf("pickHomePath = %q, want %q", got, HomePath)
	}
}

func TestPickHomePathFallsBackToFirstPage(t *testing.T) {
	routes := []*Route{
		{
			Path: "/system",
			Children: []*Route{
				{Path: "/system/role", Component: "/system/role/index"},
				{Path: "/system/user", Component: "/system/user/index"},
			},
		},
	}
	if got := pickHomePath(routes); got != "/system/role" {
		t.Fatalf("pickHomePath = %q, want /system/role", got)
	}
}

func TestPickHomePathEmptyWhenNoPage(t *testing.T) {
	routes := []*Route{
		{Path: "/system"},
		{Path: "/dashboard", Children: []*Route{{Path: "/dashboard/empty"}}},
	}
	if got := pickHomePath(routes); got != "" {
		t.Fatalf("pickHomePath = %q, want empty", got)
	}
}

func TestFirstPagePathSkipsCatalogsAndEmptyBranches(t *testing.T) {
	routes := []*Route{
		{Path: "/catalog-only"},
		{
			Path:     "/empty-catalog",
			Children: []*Route{{Path: "/empty-catalog/child"}},
		},
		{
			Path: "/system",
			Children: []*Route{
				{Path: "/system/role", Component: "/system/role/index"},
			},
		},
	}
	if got := firstPagePath(routes); got != "/system/role" {
		t.Fatalf("firstPagePath = %q, want /system/role", got)
	}
}

func TestHasPagePathRequiresPageComponent(t *testing.T) {
	routes := workbenchTreeFixture()
	if !hasPagePath(routes, HomePath) {
		t.Fatalf("hasPagePath(%q) = false, want true", HomePath)
	}
	if hasPagePath(routes, "/dashboard") {
		t.Fatal("hasPagePath treated a catalog as a page")
	}
	if hasPagePath(routes, "/missing") {
		t.Fatal("hasPagePath found a page that does not exist")
	}
}
