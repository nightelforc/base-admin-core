package service

import (
	"context"
	"fmt"
	"os"
	"testing"
	"time"

	"gorm.io/driver/postgres"
	"gorm.io/gorm"
	"gorm.io/gorm/logger"

	"github.com/nightelforc/base-admin-core/backend/internal/model"
	"github.com/nightelforc/base-admin-core/backend/internal/repository"
	"github.com/nightelforc/base-admin-core/backend/pkg/apperr"
)

// menuHarness 把菜单服务接到真实的 PostgreSQL 上；用例在事务里跑并回滚。
type menuHarness struct {
	service *MenuService
	tx      *gorm.DB
}

func newMenuHarness(t *testing.T) *menuHarness {
	t.Helper()

	dsn := os.Getenv("TEST_DATABASE_DSN")
	if dsn == "" {
		t.Skip("TEST_DATABASE_DSN is not set; skipping PostgreSQL integration test")
	}

	db, err := gorm.Open(postgres.Open(dsn), &gorm.Config{
		Logger: logger.Default.LogMode(logger.Silent),
	})
	if err != nil {
		t.Fatalf("open test database: %v", err)
	}
	t.Cleanup(func() {
		if sqlDB, err := db.DB(); err == nil {
			_ = sqlDB.Close()
		}
	})

	tx := db.Begin()
	if tx.Error != nil {
		t.Fatalf("begin test transaction: %v", tx.Error)
	}
	t.Cleanup(func() { _ = tx.Rollback().Error })

	if err := tx.AutoMigrate(&model.Menu{}, &model.User{}, &model.Role{}, &model.UserRole{}); err != nil {
		t.Fatalf("prepare test schema: %v", err)
	}

	base := repository.NewBase(tx)
	menus := repository.NewMenuRepository(base)
	users := repository.NewUserRepository(base)
	return &menuHarness{service: NewMenuService(menus, users), tx: tx}
}

func (h *menuHarness) createMenu(t *testing.T, name string) *model.Menu {
	t.Helper()

	menu := &model.Menu{
		Type:       model.MenuTypeButton,
		Name:       name,
		Title:      "旧标题",
		Permission: "custom:report:list",
		Sort:       1,
		Visible:    true,
		Status:     model.StatusEnabled,
	}
	if err := h.tx.Create(menu).Error; err != nil {
		t.Fatalf("create menu: %v", err)
	}
	return menu
}

// 调整展示只能改标题/排序/显隐，权限码、类型、名称与启停状态必须原样保留。
func TestUpdateDisplayOnlyTouchesPresentation(t *testing.T) {
	h := newMenuHarness(t)
	menu := h.createMenu(t, fmt.Sprintf("display_%d", time.Now().UnixNano()))

	if err := h.service.UpdateDisplay(context.Background(), menu.ID, MenuDisplayInput{
		Title:   "  新标题  ",
		Sort:    9,
		Visible: false,
	}); err != nil {
		t.Fatalf("UpdateDisplay: %v", err)
	}

	var got model.Menu
	if err := h.tx.First(&got, "id = ?", menu.ID).Error; err != nil {
		t.Fatalf("reload menu: %v", err)
	}

	if got.Title != "新标题" {
		t.Errorf("Title = %q, want %q", got.Title, "新标题")
	}
	if got.Sort != 9 {
		t.Errorf("Sort = %d, want 9", got.Sort)
	}
	if got.Visible {
		t.Error("Visible = true, want false")
	}
	if got.Permission != "custom:report:list" {
		t.Errorf("Permission = %q, want unchanged", got.Permission)
	}
	if got.Type != model.MenuTypeButton {
		t.Errorf("Type = %q, want unchanged", got.Type)
	}
	if got.Name != menu.Name {
		t.Errorf("Name = %q, want unchanged", got.Name)
	}
	if got.Status != model.StatusEnabled {
		t.Errorf("Status = %d, want unchanged", got.Status)
	}
}

func TestUpdateDisplayRejectsBlankTitle(t *testing.T) {
	h := newMenuHarness(t)
	menu := h.createMenu(t, fmt.Sprintf("display_%d", time.Now().UnixNano()))

	err := h.service.UpdateDisplay(context.Background(), menu.ID, MenuDisplayInput{
		Title:   "   ",
		Visible: true,
	})
	if !apperr.Is(err, apperr.ErrInvalidParams) {
		t.Fatalf("UpdateDisplay error = %v, want ErrInvalidParams", err)
	}
}

func TestUpdateDisplayRejectsUnknownMenu(t *testing.T) {
	h := newMenuHarness(t)

	err := h.service.UpdateDisplay(context.Background(), -1, MenuDisplayInput{
		Title:   "标题",
		Visible: true,
	})
	if !apperr.Is(err, apperr.ErrMenuNotFound) {
		t.Fatalf("UpdateDisplay error = %v, want ErrMenuNotFound", err)
	}
}
