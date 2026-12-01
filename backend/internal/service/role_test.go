package service

import (
	"testing"

	"github.com/nightelforc/base-admin-core/backend/internal/model"
)

// menuTreeFixture 造一棵三层的菜单树：目录 1 → 页面 2 → 按钮 3。
func menuTreeFixture() []*model.Menu {
	return []*model.Menu{
		{ID: 1, ParentID: 0, Type: model.MenuTypeCatalog, Name: "Dashboard"},
		{ID: 2, ParentID: 1, Type: model.MenuTypeMenu, Name: "Workbench"},
		{ID: 3, ParentID: 2, Type: model.MenuTypeButton, Name: "WorkbenchExport"},
	}
}

func TestExpandAncestorsCompletesChain(t *testing.T) {
	granted, err := expandAncestors(menuTreeFixture(), []int64{3})
	if err != nil {
		t.Fatalf("expandAncestors: %v", err)
	}
	want := []int64{1, 2, 3}
	if len(granted) != len(want) {
		t.Fatalf("granted = %v, want %v", granted, want)
	}
	for i, id := range want {
		if granted[i] != id {
			t.Fatalf("granted = %v, want %v", granted, want)
		}
	}
}

func TestExpandAncestorsDedupsAndSorts(t *testing.T) {
	granted, err := expandAncestors(menuTreeFixture(), []int64{3, 2, 3})
	if err != nil {
		t.Fatalf("expandAncestors: %v", err)
	}
	want := []int64{1, 2, 3}
	if len(granted) != len(want) {
		t.Fatalf("granted = %v, want %v", granted, want)
	}
	for i, id := range want {
		if granted[i] != id {
			t.Fatalf("granted = %v, want %v", granted, want)
		}
	}
}

func TestExpandAncestorsKeepsRootOnly(t *testing.T) {
	granted, err := expandAncestors(menuTreeFixture(), []int64{1})
	if err != nil {
		t.Fatalf("expandAncestors: %v", err)
	}
	if len(granted) != 1 || granted[0] != 1 {
		t.Fatalf("granted = %v, want [1]", granted)
	}
}

func TestExpandAncestorsRejectsUnknownMenu(t *testing.T) {
	if _, err := expandAncestors(menuTreeFixture(), []int64{99}); err == nil {
		t.Fatal("expandAncestors accepted a menu that does not exist")
	}
}

func TestExpandAncestorsRejectsDanglingParent(t *testing.T) {
	broken := []*model.Menu{
		{ID: 2, ParentID: 1, Type: model.MenuTypeMenu, Name: "Workbench"},
	}
	if _, err := expandAncestors(broken, []int64{2}); err == nil {
		t.Fatal("expandAncestors accepted a menu whose parent is missing")
	}
}
