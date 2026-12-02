package service

import (
	"context"
	"errors"
	"fmt"
	"os"
	"reflect"
	"testing"
	"time"

	"golang.org/x/crypto/bcrypt"
	"gorm.io/driver/postgres"
	"gorm.io/gorm"
	"gorm.io/gorm/logger"

	"github.com/nightelforc/base-admin-core/backend/internal/model"
	"github.com/nightelforc/base-admin-core/backend/internal/repository"
	"github.com/nightelforc/base-admin-core/backend/pkg/password"
)

// integrationHarness 把服务接到真实的 PostgreSQL 上。
// 用例跑在一个外层事务里并在结束时回滚，所以不会在测试库里留下数据。
type integrationHarness struct {
	service *UserService
	users   *repository.UserRepository
	tx      *gorm.DB
}

func newIntegrationHarness(t *testing.T) *integrationHarness {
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

	if err := tx.AutoMigrate(&model.User{}, &model.Role{}, &model.UserRole{}, &model.Menu{}, &model.RoleMenu{}); err != nil {
		t.Fatalf("prepare test schema: %v", err)
	}

	base := repository.NewBase(tx)
	users := repository.NewUserRepository(base)
	roles := repository.NewRoleRepository(base)
	hasher := password.NewHasher(password.Options{Cost: bcrypt.MinCost, MinLength: 8})
	return &integrationHarness{
		service: NewUserService(users, roles, hasher, nil),
		users:   users,
		tx:      tx,
	}
}

func newTestRole(t *testing.T, db *gorm.DB, suffix string) *model.Role {
	t.Helper()
	role := &model.Role{
		Code:   fmt.Sprintf("rb_%d_%s", time.Now().UnixNano(), suffix),
		Name:   "integration " + suffix,
		Status: model.StatusEnabled,
	}
	if err := db.Create(role).Error; err != nil {
		t.Fatalf("create role %s: %v", role.Code, err)
	}
	return role
}

func newTestUsername() string {
	return fmt.Sprintf("rb_%d", time.Now().UnixNano())
}

// failUserRoleWrites 在 gorm:create 之前拦截 UserRole 的插入。
// 它模拟账号/资料已经写入、随后角色分配写入失败的情况。
// 注册后立即生效，因此必须在准备数据之后调用。
func failUserRoleWrites(t *testing.T, db *gorm.DB) {
	t.Helper()
	err := db.Callback().Create().Before("gorm:create").Register("test:fail_user_roles", func(tx *gorm.DB) {
		if tx.Statement.Schema == nil || tx.Statement.Schema.ModelType != reflect.TypeOf(model.UserRole{}) {
			return
		}
		_ = tx.AddError(errors.New("injected user_roles write failure"))
	})
	if err != nil {
		t.Fatalf("register user_roles failure callback: %v", err)
	}
}

func TestUserServiceCreateRollsBackAccountWhenRoleWriteFails(t *testing.T) {
	h := newIntegrationHarness(t)
	role := newTestRole(t, h.tx, "create")
	failUserRoleWrites(t, h.tx)

	username := newTestUsername()
	_, err := h.service.Create(context.Background(), Actor{SuperAdmin: true}, CreateUserInput{
		Username: username,
		Password: "Passw0rd!",
		Nickname: "before",
		RoleIDs:  []int64{role.ID},
	})
	if err == nil {
		t.Fatal("Create succeeded despite injected user_roles failure")
	}

	var users int64
	if err := h.tx.Model(&model.User{}).Where("username = ?", username).Count(&users).Error; err != nil {
		t.Fatalf("count users: %v", err)
	}
	if users != 0 {
		t.Fatalf("account survived rolled-back create: count = %d, want 0", users)
	}

	var links int64
	if err := h.tx.Model(&model.UserRole{}).Where("role_id = ?", role.ID).Count(&links).Error; err != nil {
		t.Fatalf("count role links: %v", err)
	}
	if links != 0 {
		t.Fatalf("role link survived rolled-back create: count = %d, want 0", links)
	}
}

func TestUserServiceUpdateRollsBackProfileAndRolesWhenRoleWriteFails(t *testing.T) {
	h := newIntegrationHarness(t)
	roleA := newTestRole(t, h.tx, "update_a")
	roleB := newTestRole(t, h.tx, "update_b")

	ctx := context.Background()
	id, err := h.service.Create(ctx, Actor{SuperAdmin: true}, CreateUserInput{
		Username: newTestUsername(),
		Password: "Passw0rd!",
		Nickname: "before",
		Email:    "before@example.com",
		Status:   model.StatusEnabled,
		RoleIDs:  []int64{roleA.ID},
	})
	if err != nil {
		t.Fatalf("seed account: %v", err)
	}

	failUserRoleWrites(t, h.tx)
	// 状态保持启用，避免触发会话吊销；本用例只验证资料与角色的事务性。
	err = h.service.Update(ctx, Actor{SuperAdmin: true}, id, UpdateUserInput{
		Nickname: "after",
		Email:    "after@example.com",
		Status:   model.StatusEnabled,
		RoleIDs:  []int64{roleB.ID},
	})
	if err == nil {
		t.Fatal("Update succeeded despite injected user_roles failure")
	}

	var got model.User
	if err := h.tx.First(&got, id).Error; err != nil {
		t.Fatalf("reload account: %v", err)
	}
	if got.Nickname != "before" || got.Email != "before@example.com" || got.Status != model.StatusEnabled {
		t.Fatalf("profile changed despite rollback: nickname=%q email=%q status=%d", got.Nickname, got.Email, got.Status)
	}

	roleIDs, err := h.users.RoleIDsOfUser(ctx, id)
	if err != nil {
		t.Fatalf("reload role assignments: %v", err)
	}
	if len(roleIDs) != 1 || roleIDs[0] != roleA.ID {
		t.Fatalf("role assignments changed despite rollback: got %v, want [%d]", roleIDs, roleA.ID)
	}
}

func TestUserServiceCreateDeduplicatesRoleIDs(t *testing.T) {
	h := newIntegrationHarness(t)
	role := newTestRole(t, h.tx, "dedupe")

	ctx := context.Background()
	id, err := h.service.Create(ctx, Actor{SuperAdmin: true}, CreateUserInput{
		Username: newTestUsername(),
		Password: "Passw0rd!",
		RoleIDs:  []int64{role.ID, role.ID, role.ID},
	})
	if err != nil {
		t.Fatalf("Create with duplicate role IDs: %v", err)
	}

	roleIDs, err := h.users.RoleIDsOfUser(ctx, id)
	if err != nil {
		t.Fatalf("load role assignments: %v", err)
	}
	if len(roleIDs) != 1 || roleIDs[0] != role.ID {
		t.Fatalf("duplicate role IDs were stored: got %v, want [%d]", roleIDs, role.ID)
	}
}
